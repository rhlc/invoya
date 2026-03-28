package reminder

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rahulkp/invoya/internal/invoice"
	"github.com/rahulkp/invoya/internal/whatsapp"
	"github.com/robfig/cron/v3"
)

type reminderRule struct {
	Type     string        // d3, d7, d14
	MinAge   time.Duration // minimum age of invoice
	Message  string        // message template
	MarkOver bool          // mark as overdue
}

var rules = []reminderRule{
	{
		Type:   "d3",
		MinAge: 3 * 24 * time.Hour,
		Message: "🔔 Namaskar, aapka %s ka payment (%s) abhi bhi pending hai.\n\n" +
			"Pay here: %s\n\nDhanyavaad!",
	},
	{
		Type:   "d7",
		MinAge: 7 * 24 * time.Hour,
		Message: "🔔 Reminder: Invoice %s ka payment (%s) 7 din se pending hai.\n\n" +
			"Pay here: %s\n\nPlease jaldi se payment kar dein. Dhanyavaad!",
	},
	{
		Type:     "d14",
		MinAge:   14 * 24 * time.Hour,
		MarkOver: true,
		Message: "⚠️ Invoice %s ka payment (%s) 14 din se overdue hai.\n\n" +
			"Pay here: %s\n\nKripya turant payment karein.",
	},
}

// Scheduler sends automated payment reminders via WhatsApp.
type Scheduler struct {
	db          *pgxpool.Pool
	invoiceRepo *invoice.Repository
	waClient    *whatsapp.Client
	logger      *slog.Logger
	cron        *cron.Cron
}

func NewScheduler(db *pgxpool.Pool, invoiceRepo *invoice.Repository, waClient *whatsapp.Client, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		db:          db,
		invoiceRepo: invoiceRepo,
		waClient:    waClient,
		logger:      logger,
		cron:        cron.New(),
	}
}

func (s *Scheduler) Start() {
	// Run daily at 10 AM IST
	s.cron.AddFunc("0 10 * * *", s.runReminders)

	// Clean up old wa_message_log entries daily at 2 AM
	s.cron.AddFunc("0 2 * * *", s.cleanupMessageLog)

	s.cron.Start()
	s.logger.Info("reminder scheduler started")
}

func (s *Scheduler) Stop() {
	s.cron.Stop()
	s.logger.Info("reminder scheduler stopped")
}

func (s *Scheduler) runReminders() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	for _, rule := range rules {
		s.processRule(ctx, rule)
	}
}

func (s *Scheduler) processRule(ctx context.Context, rule reminderRule) {
	cutoff := time.Now().Add(-rule.MinAge)

	// Find invoices that are sent/overdue, issued before cutoff, with reminders enabled,
	// and haven't already received this reminder type.
	rows, err := s.db.Query(ctx, `
		SELECT i.id, i.invoice_number, i.total, i.payment_link_url, i.customer_id,
			c.phone AS customer_phone, o.phone AS owner_phone
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		JOIN owners o ON o.id = i.owner_id
		WHERE i.status IN ('sent', 'overdue')
			AND i.issued_at <= $1
			AND i.reminders_enabled = TRUE
			AND NOT EXISTS (
				SELECT 1 FROM reminders r
				WHERE r.invoice_id = i.id AND r.reminder_type = $2
			)
		LIMIT 100`,
		cutoff, rule.Type,
	)
	if err != nil {
		s.logger.Error("failed to query reminder candidates", "type", rule.Type, "error", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var (
			invoiceID      string
			invoiceNumber  string
			total          float64
			paymentLinkURL *string
			customerID     string
			customerPhone  *string
			ownerPhone     string
		)

		if err := rows.Scan(&invoiceID, &invoiceNumber, &total, &paymentLinkURL, &customerID, &customerPhone, &ownerPhone); err != nil {
			s.logger.Error("failed to scan reminder row", "error", err)
			continue
		}

		// Send reminder to customer if they have a phone number
		if customerPhone != nil && *customerPhone != "" && paymentLinkURL != nil {
			msg := fmt.Sprintf(rule.Message, invoiceNumber, invoice.FormatINR(total), *paymentLinkURL)
			if err := s.waClient.SendText(ctx, *customerPhone, msg); err != nil {
				s.logger.Error("failed to send reminder",
					"invoice", invoiceNumber,
					"customer_phone", *customerPhone,
					"error", err,
				)
				continue
			}
		}

		// Mark overdue if applicable
		if rule.MarkOver {
			if uid, err := uuid.Parse(invoiceID); err == nil {
				s.invoiceRepo.UpdateStatus(ctx, uid, invoice.StatusOverdue)
			}
		}

		// Record reminder
		s.db.Exec(ctx,
			`INSERT INTO reminders (id, invoice_id, reminder_type) VALUES (gen_random_uuid(), $1, $2)`,
			invoiceID, rule.Type,
		)

		s.logger.Info("reminder sent",
			"type", rule.Type,
			"invoice", invoiceNumber,
		)
	}
}

func (s *Scheduler) cleanupMessageLog() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tag, err := s.db.Exec(ctx,
		`DELETE FROM wa_message_log WHERE received_at < NOW() - INTERVAL '24 hours'`,
	)
	if err != nil {
		s.logger.Error("failed to cleanup message log", "error", err)
		return
	}
	s.logger.Info("message log cleanup", "deleted", tag.RowsAffected())
}

