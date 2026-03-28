package whatsapp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConvState represents the state of a WhatsApp conversation.
type ConvState string

const (
	StateIdle       ConvState = "idle"
	StateParsing    ConvState = "parsing"
	StateConfirming ConvState = "confirming"
	StateEditing    ConvState = "editing"
	StateConfirmed  ConvState = "confirmed"
	StateComplete   ConvState = "complete"
	StateError      ConvState = "error"
)

// InvoiceDraft holds the parsed invoice data during the confirmation flow.
type InvoiceDraft struct {
	CustomerName  *string     `json:"customer_name"`
	CustomerPhone *string     `json:"customer_phone"`
	Items         []DraftItem `json:"items"`
	GSTInclusive  bool        `json:"gst_inclusive"`
	Confidence    float64     `json:"confidence"`
	Notes         *string     `json:"notes"`
}

type DraftItem struct {
	Description string   `json:"description"`
	Quantity    float64  `json:"quantity"`
	UnitPrice   float64  `json:"unit_price"`
	GSTRate     *float64 `json:"gst_rate"`
	HSNCode     *string  `json:"hsn_code"`
}

// Conversation tracks the state for one owner's WhatsApp session.
type Conversation struct {
	OwnerPhone string
	State      ConvState
	Draft      *InvoiceDraft
	UpdatedAt  time.Time
	Attempts   int // Retry counter for error state
}

// MessageProcessor is the interface that the conversation manager calls
// for each state transition. Implemented by the orchestration layer.
type MessageProcessor interface {
	// ParseMessage takes raw text and returns a draft invoice.
	ParseMessage(ctx context.Context, ownerPhone, text string) (*InvoiceDraft, error)

	// ParseVoiceNote takes audio data and returns a draft invoice.
	ParseVoiceNote(ctx context.Context, ownerPhone string, audioData []byte, mime string) (*InvoiceDraft, error)

	// ConfirmInvoice finalizes the draft: generates PDF, payment link, sends to customer.
	ConfirmInvoice(ctx context.Context, ownerPhone string, draft *InvoiceDraft) error

	// FormatPreview formats a draft into a human-readable WhatsApp message.
	FormatPreview(draft *InvoiceDraft) string
}

// ConversationManager manages the state machine for all active conversations.
type ConversationManager struct {
	db        *pgxpool.Pool
	waClient  *Client
	processor MessageProcessor
	logger    *slog.Logger

	mu    sync.RWMutex
	cache map[string]*Conversation // ownerPhone → conversation
}

func NewConversationManager(db *pgxpool.Pool, waClient *Client, processor MessageProcessor, logger *slog.Logger) *ConversationManager {
	return &ConversationManager{
		db:        db,
		waClient:  waClient,
		processor: processor,
		logger:    logger,
		cache:     make(map[string]*Conversation),
	}
}

// HandleMessage is the main entry point called by the worker pool for each incoming message.
func (cm *ConversationManager) HandleMessage(ctx context.Context, msg IncomingMessage) {
	// Mark as read
	_ = cm.waClient.MarkRead(ctx, msg.MessageID)

	conv, err := cm.getOrCreate(ctx, msg.From)
	if err != nil {
		cm.logger.Error("failed to load conversation", "from", msg.From, "error", err)
		return
	}

	cm.logger.Info("processing message",
		"from", msg.From,
		"state", conv.State,
		"type", msg.Type,
	)

	switch conv.State {
	case StateIdle, StateComplete, StateError:
		cm.handleNewMessage(ctx, conv, msg)
	case StateConfirming:
		cm.handleConfirmation(ctx, conv, msg)
	case StateEditing:
		cm.handleEdit(ctx, conv, msg)
	case StateParsing, StateConfirmed:
		// Still processing a previous message — ask to wait
		_ = cm.waClient.SendText(ctx, msg.From,
			"Ek minute, aapka pichla invoice abhi process ho raha hai... ⏳")
	}
}

func (cm *ConversationManager) handleNewMessage(ctx context.Context, conv *Conversation, msg IncomingMessage) {
	cm.setState(ctx, conv, StateParsing, nil)

	var draft *InvoiceDraft
	var err error

	switch msg.Type {
	case "text":
		draft, err = cm.processor.ParseMessage(ctx, msg.From, msg.Text)
	case "audio":
		audioData, mime, dlErr := cm.waClient.DownloadMedia(ctx, msg.AudioID)
		if dlErr != nil {
			cm.logger.Error("failed to download voice note", "error", dlErr)
			cm.sendError(ctx, conv, "Voice note download nahi ho paaya. Please text mein bhejein.")
			return
		}
		draft, err = cm.processor.ParseVoiceNote(ctx, msg.From, audioData, mime)
	default:
		cm.sendError(ctx, conv, "Abhi sirf text aur voice notes support hai. Please text ya voice note bhejein.")
		return
	}

	if err != nil {
		cm.logger.Error("failed to parse message", "from", msg.From, "error", err)
		cm.sendError(ctx, conv, "Samajh nahi aaya. Please dobara bhejein with customer name, item, quantity aur price.\n\nExample: \"Sharma ji ko 2 bag cement 500 each GST 28%\"")
		return
	}

	if draft.Confidence < 0.6 {
		cm.sendError(ctx, conv, "Kuch details unclear hain. Please dobara bhejein:\n- Customer name\n- Item name, quantity, price\n\nExample: \"Ramesh 10 tiles 45 each\"")
		return
	}

	// Show preview and ask for confirmation
	preview := cm.processor.FormatPreview(draft)
	confirmMsg := preview + "\n\n✅ *Send kar doon?*\nReply: *Yes* / *No* / *Edit*"

	if err := cm.waClient.SendText(ctx, msg.From, confirmMsg); err != nil {
		cm.logger.Error("failed to send preview", "from", msg.From, "error", err)
		cm.setState(ctx, conv, StateError, nil)
		return
	}

	cm.setState(ctx, conv, StateConfirming, draft)
}

func (cm *ConversationManager) handleConfirmation(ctx context.Context, conv *Conversation, msg IncomingMessage) {
	if msg.Type != "text" {
		_ = cm.waClient.SendText(ctx, msg.From, "Please *Yes*, *No*, ya *Edit* reply karein.")
		return
	}

	input := strings.TrimSpace(strings.ToLower(msg.Text))

	switch {
	case isYes(input):
		cm.setState(ctx, conv, StateConfirmed, conv.Draft)
		_ = cm.waClient.SendText(ctx, msg.From, "Invoice bana raha hoon... ⏳")

		if err := cm.processor.ConfirmInvoice(ctx, msg.From, conv.Draft); err != nil {
			cm.logger.Error("failed to confirm invoice", "from", msg.From, "error", err)
			cm.sendError(ctx, conv, "Invoice banane mein error aaya. Please *Yes* reply karke dobara try karein.")
			return
		}

		cm.setState(ctx, conv, StateComplete, nil)

	case isNo(input):
		_ = cm.waClient.SendText(ctx, msg.From, "Invoice cancel kar diya. Naya invoice ke liye message bhejein. 👍")
		cm.setState(ctx, conv, StateIdle, nil)

	case isEdit(input):
		_ = cm.waClient.SendText(ctx, msg.From, "Kya change karna hai? Poora message dobara bhej dein with corrections.")
		cm.setState(ctx, conv, StateEditing, conv.Draft)

	default:
		_ = cm.waClient.SendText(ctx, msg.From, "Please reply karein:\n*Yes* - invoice bhejne ke liye\n*No* - cancel karne ke liye\n*Edit* - changes karne ke liye")
	}
}

func (cm *ConversationManager) handleEdit(ctx context.Context, conv *Conversation, msg IncomingMessage) {
	// Treat the edit as a fresh message — re-parse
	cm.handleNewMessage(ctx, conv, msg)
}

func (cm *ConversationManager) sendError(ctx context.Context, conv *Conversation, message string) {
	conv.Attempts++
	_ = cm.waClient.SendText(ctx, conv.OwnerPhone, message)

	if conv.Attempts >= 3 {
		_ = cm.waClient.SendText(ctx, conv.OwnerPhone,
			"Kai baar error aa raha hai. Aap dashboard se bhi invoice bana sakte hain.")
		cm.setState(ctx, conv, StateIdle, nil)
		return
	}

	cm.setState(ctx, conv, StateError, conv.Draft)
}

func (cm *ConversationManager) getOrCreate(ctx context.Context, ownerPhone string) (*Conversation, error) {
	// Check cache first
	cm.mu.RLock()
	if conv, ok := cm.cache[ownerPhone]; ok {
		cm.mu.RUnlock()
		// Expire stale conversations (10 min idle)
		if time.Since(conv.UpdatedAt) > 10*time.Minute {
			cm.mu.Lock()
			conv.State = StateIdle
			conv.Draft = nil
			conv.Attempts = 0
			conv.UpdatedAt = time.Now()
			cm.mu.Unlock()
		}
		return conv, nil
	}
	cm.mu.RUnlock()

	// Load from DB
	conv := &Conversation{
		OwnerPhone: ownerPhone,
		State:      StateIdle,
		UpdatedAt:  time.Now(),
	}

	var state string
	var draftJSON []byte
	err := cm.db.QueryRow(ctx,
		`SELECT state, draft_data, updated_at FROM conversations WHERE owner_phone = $1`,
		ownerPhone,
	).Scan(&state, &draftJSON, &conv.UpdatedAt)

	if err == nil {
		conv.State = ConvState(state)
		if draftJSON != nil {
			var draft InvoiceDraft
			if json.Unmarshal(draftJSON, &draft) == nil {
				conv.Draft = &draft
			}
		}
		// Expire stale DB conversations
		if time.Since(conv.UpdatedAt) > 10*time.Minute {
			conv.State = StateIdle
			conv.Draft = nil
		}
	}
	// If not found in DB, use the default idle state

	cm.mu.Lock()
	cm.cache[ownerPhone] = conv
	cm.mu.Unlock()

	return conv, nil
}

func (cm *ConversationManager) setState(ctx context.Context, conv *Conversation, state ConvState, draft *InvoiceDraft) {
	cm.mu.Lock()
	conv.State = state
	conv.Draft = draft
	conv.UpdatedAt = time.Now()
	if state == StateIdle {
		conv.Attempts = 0
	}
	cm.mu.Unlock()

	// Persist to DB (best-effort, cache is source of truth for active convos)
	var draftJSON []byte
	if draft != nil {
		draftJSON, _ = json.Marshal(draft)
	}

	_, err := cm.db.Exec(ctx,
		`INSERT INTO conversations (owner_phone, state, draft_data, updated_at)
		 VALUES ($1, $2, $3, NOW())
		 ON CONFLICT (owner_phone) DO UPDATE
		 SET state = $2, draft_data = $3, updated_at = NOW()`,
		conv.OwnerPhone, string(state), draftJSON,
	)
	if err != nil {
		cm.logger.Error("failed to persist conversation state",
			"phone", conv.OwnerPhone,
			"state", state,
			"error", err,
		)
	}
}

// Worker starts n goroutines consuming from the message queue.
func (cm *ConversationManager) StartWorkers(ctx context.Context, queue <-chan IncomingMessage, n int, dedup *Deduplicator) {
	for i := 0; i < n; i++ {
		go func(workerID int) {
			cm.logger.Info("worker started", "worker_id", workerID)
			for msg := range queue {
				// DB-level dedup check
				dup, err := dedup.CheckAndMark(ctx, msg.MessageID)
				if err != nil {
					cm.logger.Error("dedup check failed", "error", err, "message_id", msg.MessageID)
					continue
				}
				if dup {
					cm.logger.Debug("duplicate message (db)", "message_id", msg.MessageID)
					continue
				}

				msgCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				cm.HandleMessage(msgCtx, msg)
				cancel()
			}
		}(i)
	}
}

func isYes(s string) bool {
	switch s {
	case "yes", "y", "haan", "ha", "haa", "ok", "okay", "send", "bhej", "bhejo", "bhej do", "send karo", "yes please":
		return true
	}
	return false
}

func isNo(s string) bool {
	switch s {
	case "no", "n", "nahi", "nah", "na", "cancel", "mat bhejo", "ruk", "ruko", "nope":
		return true
	}
	return false
}

func isEdit(s string) bool {
	switch s {
	case "edit", "change", "modify", "badal", "badlo", "correction", "galat", "wrong", "fix":
		return true
	}
	return strings.HasPrefix(s, "edit") || strings.HasPrefix(s, "change") || strings.HasPrefix(s, "badal")
}

// FormatDraftPreview generates a human-readable preview of the invoice draft.
// This is a default implementation; the MessageProcessor can override it.
func FormatDraftPreview(draft *InvoiceDraft) string {
	var b strings.Builder

	b.WriteString("📋 *Invoice Preview*\n\n")

	if draft.CustomerName != nil {
		b.WriteString(fmt.Sprintf("*Customer:* %s\n", *draft.CustomerName))
	}

	b.WriteString("\n*Items:*\n")
	var subtotal float64
	for i, item := range draft.Items {
		lineTotal := item.Quantity * item.UnitPrice
		subtotal += lineTotal
		b.WriteString(fmt.Sprintf("%d. %s\n   %g × ₹%.2f = ₹%.2f",
			i+1, item.Description, item.Quantity, item.UnitPrice, lineTotal))
		if item.GSTRate != nil {
			b.WriteString(fmt.Sprintf(" (GST %g%%)", *item.GSTRate))
		}
		b.WriteString("\n")
	}

	b.WriteString(fmt.Sprintf("\n*Subtotal:* ₹%.2f", subtotal))

	// Calculate GST
	var totalGST float64
	for _, item := range draft.Items {
		if item.GSTRate != nil {
			lineTotal := item.Quantity * item.UnitPrice
			totalGST += lineTotal * (*item.GSTRate / 100)
		}
	}

	if totalGST > 0 {
		b.WriteString(fmt.Sprintf("\n*GST:* ₹%.2f", totalGST))
		b.WriteString(fmt.Sprintf("\n*Total:* ₹%.2f", subtotal+totalGST))
	} else {
		b.WriteString(fmt.Sprintf("\n*Total:* ₹%.2f", subtotal))
	}

	return b.String()
}
