package orchestrator

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/rahulkp/invoya/internal/customer"
	"github.com/rahulkp/invoya/internal/hsn"
	"github.com/rahulkp/invoya/internal/invoice"
	"github.com/rahulkp/invoya/internal/nlp"
	"github.com/rahulkp/invoya/internal/owner"
	"github.com/rahulkp/invoya/internal/payment"
	"github.com/rahulkp/invoya/internal/whatsapp"
)

// Orchestrator implements whatsapp.MessageProcessor, wiring all modules together.
type Orchestrator struct {
	parser       *nlp.Parser
	hsnLookup    *hsn.Lookup
	invoiceSvc   *invoice.Service
	pdfGen       *invoice.PDFGenerator
	razorpay     *payment.RazorpayClient
	waClient     *whatsapp.Client
	ownerRepo    *owner.Repository
	customerRepo *customer.Repository
	logger       *slog.Logger
}

func New(
	parser *nlp.Parser,
	hsnLookup *hsn.Lookup,
	invoiceSvc *invoice.Service,
	pdfGen *invoice.PDFGenerator,
	razorpay *payment.RazorpayClient,
	waClient *whatsapp.Client,
	ownerRepo *owner.Repository,
	customerRepo *customer.Repository,
	logger *slog.Logger,
) *Orchestrator {
	return &Orchestrator{
		parser:       parser,
		hsnLookup:    hsnLookup,
		invoiceSvc:   invoiceSvc,
		pdfGen:       pdfGen,
		razorpay:     razorpay,
		waClient:     waClient,
		ownerRepo:    ownerRepo,
		customerRepo: customerRepo,
		logger:       logger,
	}
}

// ParseMessage implements whatsapp.MessageProcessor.
func (o *Orchestrator) ParseMessage(ctx context.Context, ownerPhone, text string) (*whatsapp.InvoiceDraft, error) {
	parsed, err := o.parser.ParseText(ctx, text)
	if err != nil {
		return nil, err
	}
	return o.toDraft(ctx, ownerPhone, parsed)
}

// ParseVoiceNote implements whatsapp.MessageProcessor.
func (o *Orchestrator) ParseVoiceNote(ctx context.Context, ownerPhone string, audioData []byte, mime string) (*whatsapp.InvoiceDraft, error) {
	parsed, err := o.parser.ParseAudio(ctx, audioData, mime)
	if err != nil {
		return nil, err
	}
	return o.toDraft(ctx, ownerPhone, parsed)
}

// FormatPreview implements whatsapp.MessageProcessor.
func (o *Orchestrator) FormatPreview(draft *whatsapp.InvoiceDraft) string {
	return whatsapp.FormatDraftPreview(draft)
}

// ConfirmInvoice implements whatsapp.MessageProcessor.
// This is the core flow: create invoice → generate payment link → generate PDF → send via WhatsApp.
func (o *Orchestrator) ConfirmInvoice(ctx context.Context, ownerPhone string, draft *whatsapp.InvoiceDraft) error {
	// 1. Look up owner
	ow, err := o.ownerRepo.GetByPhone(ctx, ownerPhone)
	if err != nil || ow == nil {
		return fmt.Errorf("owner not found for phone %s: %w", ownerPhone, err)
	}

	if !ow.OnboardingDone {
		_ = o.waClient.SendText(ctx, ownerPhone,
			"Pehle onboarding complete karein. Dashboard pe jaake apni business details bharen.")
		return fmt.Errorf("owner onboarding not complete")
	}

	// 2. Find or create customer
	customerName := "Customer"
	if draft.CustomerName != nil && *draft.CustomerName != "" {
		customerName = *draft.CustomerName
	}
	cust, err := o.customerRepo.FindOrCreate(ctx, ow.ID, customerName, draft.CustomerPhone)
	if err != nil {
		return fmt.Errorf("finding/creating customer: %w", err)
	}

	// 3. Determine GST type
	gstType := invoice.GSTIntraState
	if ow.StateCode != nil && cust.StateCode != nil && *ow.StateCode != *cust.StateCode {
		gstType = invoice.GSTInterState
	}
	if ow.GSTIN == nil || *ow.GSTIN == "" {
		gstType = invoice.GSTExempt
	}

	// 4. Create invoice
	inv, err := o.invoiceSvc.CreateFromDraft(ctx, ow.ID, cust.ID, draft, gstType)
	if err != nil {
		return fmt.Errorf("creating invoice: %w", err)
	}

	// 5. Create Razorpay payment link
	customerPhone := ""
	if cust.Phone != nil {
		customerPhone = *cust.Phone
	}
	link, err := o.razorpay.CreatePaymentLink(ctx,
		inv.Total, inv.InvoiceNumber,
		cust.Name, customerPhone,
		inv.ID.String(), inv.InvoiceNumber,
	)
	if err != nil {
		o.logger.Error("failed to create payment link", "error", err)
		// Continue without payment link — invoice is still valid
	} else {
		if err := o.invoiceSvc.SetPaymentLink(ctx, inv.ID, link.ID, link.ShortURL); err != nil {
			o.logger.Error("failed to save payment link", "error", err)
		}
		inv.PaymentLinkID = &link.ID
		inv.PaymentLinkURL = &link.ShortURL
	}

	// 6. Generate PDF
	ownerInfo := invoice.OwnerInfo{
		BusinessName: ow.BusinessName,
		Address:      ow.Address,
		Phone:        ow.Phone,
	}
	if ow.GSTIN != nil {
		ownerInfo.GSTIN = *ow.GSTIN
	}
	if ow.BankName != nil {
		ownerInfo.BankName = *ow.BankName
	}
	if ow.BankAccountNumber != nil {
		ownerInfo.AccountNo = *ow.BankAccountNumber
	}
	if ow.BankIFSC != nil {
		ownerInfo.IFSC = *ow.BankIFSC
	}

	custInfo := invoice.CustomerInfo{
		Name: cust.Name,
	}
	if cust.Phone != nil {
		custInfo.Phone = *cust.Phone
	}
	if cust.Address != nil {
		custInfo.Address = *cust.Address
	}
	if cust.GSTIN != nil {
		custInfo.GSTIN = *cust.GSTIN
	}

	pdfBytes, err := o.pdfGen.Generate(inv, ownerInfo, custInfo)
	if err != nil {
		o.logger.Error("failed to generate PDF", "error", err)
		// Send text-only fallback
		return o.sendTextFallback(ctx, ownerPhone, inv)
	}

	// 7. Upload PDF to S3 (TODO: implement S3 upload)
	// For now, we'll store locally. In production, upload to S3 and get URL.
	_ = pdfBytes // TODO: upload to S3, get URL, call invoiceSvc.SetPDFURL

	// 8. Update invoice status to sent
	if err := o.invoiceSvc.UpdateStatus(ctx, inv.ID, invoice.StatusSent); err != nil {
		o.logger.Error("failed to update invoice status", "error", err)
	}

	// 9. Update customer totals
	_ = o.customerRepo.UpdateTotals(ctx, cust.ID)

	// 10. Send confirmation to owner via WhatsApp
	msg := fmt.Sprintf("✅ Invoice *%s* bana diya!\n\n"+
		"Customer: %s\n"+
		"Total: %s\n",
		inv.InvoiceNumber, cust.Name, invoice.FormatINR(inv.Total))

	if inv.PaymentLinkURL != nil {
		msg += fmt.Sprintf("\nPayment link: %s", *inv.PaymentLinkURL)
	}

	_ = o.waClient.SendText(ctx, ownerPhone, msg)

	// TODO: Send PDF document via WhatsApp once S3 upload is implemented
	// _ = o.waClient.SendDocument(ctx, ownerPhone, pdfURL, inv.InvoiceNumber+".pdf", "Invoice "+inv.InvoiceNumber)

	return nil
}

// HandlePaymentReceived is called by the Razorpay webhook when a payment is confirmed.
func (o *Orchestrator) HandlePaymentReceived(invoiceID, razorpayPaymentID string, amount float64, method, bank string, paidAt time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	id, err := uuid.Parse(invoiceID)
	if err != nil {
		return fmt.Errorf("invalid invoice ID: %w", err)
	}

	// Mark invoice as paid
	if err := o.invoiceSvc.MarkPaid(ctx, id, paidAt); err != nil {
		return fmt.Errorf("marking invoice paid: %w", err)
	}

	// Get invoice details for notification
	inv, err := o.invoiceSvc.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("getting invoice: %w", err)
	}

	// Update customer totals
	_ = o.customerRepo.UpdateTotals(ctx, inv.CustomerID)

	// Get owner for notification
	ow, err := o.ownerRepo.GetByID(ctx, inv.OwnerID)
	if err != nil {
		return fmt.Errorf("getting owner: %w", err)
	}

	// Notify owner
	msg := fmt.Sprintf("💰 Payment received!\n\n"+
		"Invoice: %s\n"+
		"Amount: %s\n"+
		"Method: %s\n"+
		"Customer: %s",
		inv.InvoiceNumber, invoice.FormatINR(amount), method, inv.CustomerName)

	_ = o.waClient.SendText(ctx, ow.Phone, msg)

	return nil
}

func (o *Orchestrator) toDraft(ctx context.Context, ownerPhone string, parsed *nlp.ParsedInvoice) (*whatsapp.InvoiceDraft, error) {
	// Look up owner for HSN resolution
	ow, _ := o.ownerRepo.GetByPhone(ctx, ownerPhone)
	ownerID := ""
	if ow != nil {
		ownerID = ow.ID.String()
	}

	draft := &whatsapp.InvoiceDraft{
		CustomerName:  parsed.CustomerName,
		CustomerPhone: parsed.CustomerPhone,
		GSTInclusive:  parsed.GSTInclusive,
		Confidence:    parsed.Confidence,
		Notes:         parsed.Notes,
	}

	for _, item := range parsed.Items {
		di := whatsapp.DraftItem{
			Description: item.Description,
			Quantity:    item.Quantity,
			UnitPrice:   item.UnitPrice,
			GSTRate:     item.GSTRate,
		}

		// Resolve HSN code
		match := o.hsnLookup.Resolve(ctx, ownerID, item.Description, item.HSNCode)
		if match != nil {
			di.HSNCode = &match.Code
			// If no GST rate from parsing, use HSN data
			if di.GSTRate == nil && match.GSTRate > 0 {
				rate := match.GSTRate
				di.GSTRate = &rate
			}
		} else if item.HSNCode != nil {
			di.HSNCode = item.HSNCode
		}

		draft.Items = append(draft.Items, di)
	}

	return draft, nil
}

func (o *Orchestrator) sendTextFallback(ctx context.Context, ownerPhone string, inv *invoice.Invoice) error {
	msg := fmt.Sprintf("📋 Invoice *%s*\n\n", inv.InvoiceNumber)
	for _, item := range inv.LineItems {
		msg += fmt.Sprintf("• %s × %g = %s\n", item.Description, item.Quantity, invoice.FormatINR(item.Total))
	}
	msg += fmt.Sprintf("\nTotal: %s\n%s", invoice.FormatINR(inv.Total), inv.AmountInWords)
	if inv.PaymentLinkURL != nil {
		msg += fmt.Sprintf("\n\nPay: %s", *inv.PaymentLinkURL)
	}
	return o.waClient.SendText(ctx, ownerPhone, msg)
}
