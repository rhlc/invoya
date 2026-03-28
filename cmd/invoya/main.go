package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/rahulkp/invoya/internal/config"
	"github.com/rahulkp/invoya/internal/customer"
	"github.com/rahulkp/invoya/internal/hsn"
	"github.com/rahulkp/invoya/internal/invoice"
	"github.com/rahulkp/invoya/internal/nlp"
	"github.com/rahulkp/invoya/internal/orchestrator"
	"github.com/rahulkp/invoya/internal/owner"
	"github.com/rahulkp/invoya/internal/payment"
	"github.com/rahulkp/invoya/internal/platform"
	"github.com/rahulkp/invoya/internal/reminder"
	"github.com/rahulkp/invoya/internal/server"
	"github.com/rahulkp/invoya/internal/whatsapp"
)

func main() {
	logger := platform.NewLogger()

	if err := run(logger); err != nil {
		logger.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Load config
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Connect to database
	db, err := platform.NewDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	// Run migrations
	if err := platform.RunMigrations(logger, cfg.DatabaseURL, "migrations"); err != nil {
		return err
	}

	// --- Repositories ---
	ownerRepo := owner.NewRepository(db)
	customerRepo := customer.NewRepository(db)
	invoiceRepo := invoice.NewRepository(db)

	// --- Services ---
	pdfGen := invoice.NewPDFGenerator()
	invoiceSvc := invoice.NewService(db, invoiceRepo, pdfGen, logger)
	parser := nlp.NewParser(cfg.GeminiAPIKey, cfg.GeminiModel, logger)
	hsnLookup := hsn.NewLookup(db)
	razorpayClient := payment.NewRazorpayClient(cfg.RazorpayKeyID, cfg.RazorpayKeySecret, logger)

	// --- WhatsApp ---
	waClient := whatsapp.NewClient(cfg.WhatsAppToken, cfg.WhatsAppPhoneID, cfg.WhatsAppAPIURL, logger)
	waDedup := whatsapp.NewDeduplicator(db, 256)
	waHandler := whatsapp.NewHandler(cfg.WhatsAppVerifyToken, cfg.WhatsAppPhoneID, logger, waDedup, 500)

	// --- Orchestrator (implements whatsapp.MessageProcessor) ---
	orch := orchestrator.New(
		parser, hsnLookup, invoiceSvc, pdfGen, razorpayClient,
		waClient, ownerRepo, customerRepo, logger,
	)

	// --- Conversation manager + workers ---
	convManager := whatsapp.NewConversationManager(db, waClient, orch, logger)
	convManager.StartWorkers(ctx, waHandler.Queue(), 10, waDedup)

	// --- Razorpay webhook ---
	razorpayWebhook := payment.NewWebhookHandler(
		cfg.RazorpayWebhookSecret, db, orch.HandlePaymentReceived, logger,
	)

	// --- Reminder scheduler ---
	reminderSched := reminder.NewScheduler(db, invoiceRepo, waClient, logger)
	reminderSched.Start()
	defer reminderSched.Stop()

	// --- Invoice handlers ---
	invoiceHandler := invoice.NewHandler(invoiceSvc, logger)

	// --- Build server + register routes ---
	srv := server.New(cfg, logger)
	r := srv.Router()

	// WhatsApp webhooks
	r.Get("/api/webhooks/whatsapp", waHandler.Verify)
	r.Post("/api/webhooks/whatsapp", waHandler.Receive)

	// Razorpay webhook
	r.Post("/api/webhooks/razorpay", razorpayWebhook.ServeHTTP)

	// Dashboard API
	invoiceHandler.RegisterRoutes(r)

	// --- Start server ---
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.Start()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case sig := <-shutdown:
		logger.Info("shutdown signal received", "signal", sig)
		shutdownCtx, shutdownCancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}

	return nil
}
