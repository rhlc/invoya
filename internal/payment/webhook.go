package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// WebhookEvent represents a Razorpay webhook event.
type WebhookEvent struct {
	Entity  string `json:"entity"`
	EventID string `json:"event_id"`  // not in older versions
	Event   string `json:"event"`
	Payload struct {
		PaymentLink struct {
			Entity struct {
				ID        string `json:"id"`
				Status    string `json:"status"`
				ShortURL  string `json:"short_url"`
				Notes     map[string]string `json:"notes"`
			} `json:"entity"`
		} `json:"payment_link"`
		Payment struct {
			Entity struct {
				ID     string  `json:"id"`
				Amount int64   `json:"amount"` // paise
				Method string  `json:"method"` // upi, card, netbanking, wallet
				Bank   string  `json:"bank"`
			} `json:"entity"`
		} `json:"payment"`
	} `json:"payload"`
	CreatedAt int64 `json:"created_at"`
}

// PaymentReceivedHandler is called when a payment is confirmed.
type PaymentReceivedHandler func(invoiceID, razorpayPaymentID string, amount float64, method, bank string, paidAt time.Time) error

// WebhookHandler processes Razorpay webhook events.
type WebhookHandler struct {
	webhookSecret string
	db            *pgxpool.Pool
	onPayment     PaymentReceivedHandler
	logger        *slog.Logger
}

func NewWebhookHandler(webhookSecret string, db *pgxpool.Pool, onPayment PaymentReceivedHandler, logger *slog.Logger) *WebhookHandler {
	return &WebhookHandler{
		webhookSecret: webhookSecret,
		db:            db,
		onPayment:     onPayment,
		logger:        logger,
	}
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.logger.Error("failed to read webhook body", "error", err)
		w.WriteHeader(http.StatusOK)
		return
	}

	// Verify HMAC-SHA256 signature
	signature := r.Header.Get("X-Razorpay-Signature")
	if !h.verifySignature(body, signature) {
		h.logger.Warn("invalid webhook signature")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var event WebhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		h.logger.Error("failed to decode webhook event", "error", err)
		w.WriteHeader(http.StatusOK)
		return
	}

	// Use a stable event ID for idempotency
	eventID := event.EventID
	if eventID == "" {
		// Fallback: use payment link ID + event type
		eventID = event.Payload.PaymentLink.Entity.ID + ":" + event.Event
	}

	// Idempotency check
	processed, err := h.isEventProcessed(r.Context(), eventID)
	if err != nil {
		h.logger.Error("idempotency check failed", "error", err)
		w.WriteHeader(http.StatusOK)
		return
	}
	if processed {
		h.logger.Debug("duplicate webhook event", "event_id", eventID)
		w.WriteHeader(http.StatusOK)
		return
	}

	// Process event
	switch event.Event {
	case "payment_link.paid":
		h.handlePaymentLinkPaid(r, event)
	default:
		h.logger.Debug("unhandled webhook event", "event", event.Event)
	}

	// Mark as processed
	h.markEventProcessed(r.Context(), eventID, event.Event, body)

	w.WriteHeader(http.StatusOK)
}

func (h *WebhookHandler) handlePaymentLinkPaid(r *http.Request, event WebhookEvent) {
	link := event.Payload.PaymentLink.Entity
	payment := event.Payload.Payment.Entity

	invoiceID, ok := link.Notes["invoice_id"]
	if !ok {
		h.logger.Error("payment_link.paid missing invoice_id in notes", "link_id", link.ID)
		return
	}

	amount := float64(payment.Amount) / 100 // paise → rupees
	paidAt := time.Unix(event.CreatedAt, 0)

	if err := h.onPayment(invoiceID, payment.ID, amount, payment.Method, payment.Bank, paidAt); err != nil {
		h.logger.Error("failed to process payment",
			"invoice_id", invoiceID,
			"payment_id", payment.ID,
			"error", err,
		)
	}
}

func (h *WebhookHandler) verifySignature(body []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(h.webhookSecret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func (h *WebhookHandler) isEventProcessed(ctx context.Context, eventID string) (bool, error) {
	var count int
	err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM razorpay_events WHERE event_id = $1`, eventID).Scan(&count)
	return count > 0, err
}

func (h *WebhookHandler) markEventProcessed(ctx context.Context, eventID, eventType string, payload []byte) {
	_, _ = h.db.Exec(ctx, `INSERT INTO razorpay_events (event_id, event_type, payload) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		eventID, eventType, payload,
	)
}
