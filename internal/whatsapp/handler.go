package whatsapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// Handler processes inbound WhatsApp webhook events.
type Handler struct {
	verifyToken string
	phoneID     string
	logger      *slog.Logger
	dedup       *Deduplicator
	queue       chan IncomingMessage
}

func NewHandler(verifyToken, phoneID string, logger *slog.Logger, dedup *Deduplicator, queueSize int) *Handler {
	h := &Handler{
		verifyToken: verifyToken,
		phoneID:     phoneID,
		logger:      logger,
		dedup:       dedup,
		queue:       make(chan IncomingMessage, queueSize),
	}
	return h
}

// Queue returns the message channel for workers to consume.
func (h *Handler) Queue() <-chan IncomingMessage {
	return h.queue
}

// Verify handles the GET webhook verification challenge from Meta.
func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("hub.mode")
	token := r.URL.Query().Get("hub.verify_token")
	challenge := r.URL.Query().Get("hub.challenge")

	if mode == "subscribe" && token == h.verifyToken {
		h.logger.Info("webhook verified")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(challenge))
		return
	}

	h.logger.Warn("webhook verification failed", "mode", mode)
	w.WriteHeader(http.StatusForbidden)
}

// Receive handles POST webhook events. Returns 200 immediately,
// then enqueues messages for async processing.
func (h *Handler) Receive(w http.ResponseWriter, r *http.Request) {
	var payload WebhookPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		h.logger.Error("failed to decode webhook payload", "error", err)
		w.WriteHeader(http.StatusOK) // Still 200 to prevent retries
		return
	}

	// Always respond 200 immediately
	w.WriteHeader(http.StatusOK)

	// Extract and enqueue messages
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			if change.Field != "messages" {
				continue
			}

			// Build profile name lookup from contacts
			profiles := make(map[string]string)
			for _, c := range change.Value.Contacts {
				profiles[c.WaID] = c.Profile.Name
			}

			for _, msg := range change.Value.Messages {
				incoming := h.toIncoming(msg, profiles)
				if incoming == nil {
					continue
				}

				// Dedup check (in-memory fast path)
				if h.dedup.IsDuplicateLocal(incoming.MessageID) {
					h.logger.Debug("duplicate message (local)", "message_id", incoming.MessageID)
					continue
				}

				// Enqueue for async processing
				select {
				case h.queue <- *incoming:
					h.logger.Debug("message enqueued",
						"message_id", incoming.MessageID,
						"from", incoming.From,
						"type", incoming.Type,
					)
				default:
					h.logger.Warn("message queue full, dropping message",
						"message_id", incoming.MessageID,
						"from", incoming.From,
					)
				}
			}
		}
	}
}

func (h *Handler) toIncoming(msg Message, profiles map[string]string) *IncomingMessage {
	incoming := &IncomingMessage{
		MessageID:   msg.ID,
		From:        msg.From,
		ProfileName: profiles[msg.From],
		Type:        msg.Type,
		ReceivedAt:  time.Now(),
	}

	switch msg.Type {
	case "text":
		if msg.Text == nil {
			return nil
		}
		incoming.Text = msg.Text.Body
	case "audio":
		if msg.Audio == nil {
			return nil
		}
		incoming.AudioID = msg.Audio.ID
		incoming.AudioMIME = msg.Audio.MIMEType
	default:
		// Unsupported message type for now
		h.logger.Debug("unsupported message type", "type", msg.Type, "from", msg.From)
		return nil
	}

	return incoming
}
