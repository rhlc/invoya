package invoice

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rahulkp/invoya/internal/whatsapp"
)

// Service contains invoice business logic.
type Service struct {
	db   *pgxpool.Pool
	repo *Repository
	pdf  *PDFGenerator
	logger *slog.Logger
}

func NewService(db *pgxpool.Pool, repo *Repository, pdf *PDFGenerator, logger *slog.Logger) *Service {
	return &Service{
		db:     db,
		repo:   repo,
		pdf:    pdf,
		logger: logger,
	}
}

// CreateFromDraft builds an Invoice from a parsed WhatsApp draft.
func (s *Service) CreateFromDraft(ctx context.Context, ownerID, customerID uuid.UUID, draft *whatsapp.InvoiceDraft, gstType GSTType) (*Invoice, error) {
	// Generate invoice number
	number, err := NextNumber(ctx, s.db, ownerID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	dueDate := now.AddDate(0, 0, 30) // 30-day payment terms

	inv := &Invoice{
		ID:               uuid.New(),
		OwnerID:          ownerID,
		CustomerID:       customerID,
		InvoiceNumber:    number,
		Status:           StatusConfirmed,
		GSTType:          gstType,
		RemindersEnabled: true,
		IssuedAt:         &now,
		DueDate:          &dueDate,
	}

	if draft.Notes != nil {
		inv.Notes = draft.Notes
	}

	// Build line items and compute totals
	var items []LineItem
	var subtotal, totalCGST, totalSGST, totalIGST float64

	for i, d := range draft.Items {
		item := LineItem{
			ID:          uuid.New(),
			InvoiceID:   inv.ID,
			Description: d.Description,
			Quantity:    d.Quantity,
			UnitPrice:   d.UnitPrice,
			SortOrder:   i,
		}

		if d.HSNCode != nil {
			item.HSNCode = d.HSNCode
		}

		lineAmount := d.Quantity * d.UnitPrice

		if d.GSTRate != nil {
			item.GSTRate = *d.GSTRate
			item.GSTAmount = roundTo2(lineAmount * (*d.GSTRate / 100))
		}

		item.Total = roundTo2(lineAmount + item.GSTAmount)
		subtotal += lineAmount

		// Split GST based on type
		switch gstType {
		case GSTIntraState:
			half := roundTo2(item.GSTAmount / 2)
			totalCGST += half
			totalSGST += half
		case GSTInterState:
			totalIGST += item.GSTAmount
		}

		items = append(items, item)
	}

	inv.Subtotal = roundTo2(subtotal)
	inv.CGSTTotal = roundTo2(totalCGST)
	inv.SGSTTotal = roundTo2(totalSGST)
	inv.IGSTTotal = roundTo2(totalIGST)
	inv.Total = roundTo2(subtotal + totalCGST + totalSGST + totalIGST)
	inv.AmountInWords = AmountInWords(inv.Total)

	if err := s.repo.Create(ctx, inv, items); err != nil {
		return nil, fmt.Errorf("creating invoice: %w", err)
	}

	inv.LineItems = items
	return inv, nil
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*Invoice, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, filter ListFilter) ([]Invoice, int, error) {
	return s.repo.List(ctx, filter)
}

func (s *Service) UpdateStatus(ctx context.Context, id uuid.UUID, status Status) error {
	return s.repo.UpdateStatus(ctx, id, status)
}

func (s *Service) MarkPaid(ctx context.Context, id uuid.UUID, paidAt time.Time) error {
	return s.repo.MarkPaid(ctx, id, paidAt)
}

func (s *Service) SetPDFURL(ctx context.Context, id uuid.UUID, url string) error {
	return s.repo.UpdatePDFURL(ctx, id, url)
}

func (s *Service) SetPaymentLink(ctx context.Context, id uuid.UUID, linkID, linkURL string) error {
	return s.repo.UpdatePaymentLink(ctx, id, linkID, linkURL)
}

func roundTo2(f float64) float64 {
	return math.Round(f*100) / 100
}
