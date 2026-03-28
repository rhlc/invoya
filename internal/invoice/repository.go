package invoice

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, inv *Invoice, items []LineItem) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO invoices (
			id, owner_id, customer_id, invoice_number, status, gst_type,
			subtotal, cgst_total, sgst_total, igst_total, total,
			amount_in_words, pdf_url, payment_link_id, payment_link_url,
			due_date, notes, reminders_enabled, issued_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14, $15,
			$16, $17, $18, $19
		)`,
		inv.ID, inv.OwnerID, inv.CustomerID, inv.InvoiceNumber, inv.Status, inv.GSTType,
		inv.Subtotal, inv.CGSTTotal, inv.SGSTTotal, inv.IGSTTotal, inv.Total,
		inv.AmountInWords, inv.PDFURL, inv.PaymentLinkID, inv.PaymentLinkURL,
		inv.DueDate, inv.Notes, inv.RemindersEnabled, inv.IssuedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting invoice: %w", err)
	}

	for i, item := range items {
		_, err = tx.Exec(ctx, `
			INSERT INTO line_items (
				id, invoice_id, description, hsn_code, quantity,
				unit_price, gst_rate, gst_amount, total, sort_order
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			item.ID, inv.ID, item.Description, item.HSNCode, item.Quantity,
			item.UnitPrice, item.GSTRate, item.GSTAmount, item.Total, i,
		)
		if err != nil {
			return fmt.Errorf("inserting line item %d: %w", i, err)
		}
	}

	return tx.Commit(ctx)
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*Invoice, error) {
	inv := &Invoice{}
	err := r.db.QueryRow(ctx, `
		SELECT i.id, i.owner_id, i.customer_id, i.invoice_number, i.status, i.gst_type,
			i.subtotal, i.cgst_total, i.sgst_total, i.igst_total, i.total,
			i.amount_in_words, i.pdf_url, i.payment_link_id, i.payment_link_url,
			i.due_date, i.notes, i.reminders_enabled, i.issued_at, i.paid_at,
			i.created_at, i.updated_at,
			c.name
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		WHERE i.id = $1`, id,
	).Scan(
		&inv.ID, &inv.OwnerID, &inv.CustomerID, &inv.InvoiceNumber, &inv.Status, &inv.GSTType,
		&inv.Subtotal, &inv.CGSTTotal, &inv.SGSTTotal, &inv.IGSTTotal, &inv.Total,
		&inv.AmountInWords, &inv.PDFURL, &inv.PaymentLinkID, &inv.PaymentLinkURL,
		&inv.DueDate, &inv.Notes, &inv.RemindersEnabled, &inv.IssuedAt, &inv.PaidAt,
		&inv.CreatedAt, &inv.UpdatedAt,
		&inv.CustomerName,
	)
	if err != nil {
		return nil, fmt.Errorf("getting invoice: %w", err)
	}

	items, err := r.GetLineItems(ctx, inv.ID)
	if err != nil {
		return nil, err
	}
	inv.LineItems = items

	return inv, nil
}

func (r *Repository) GetLineItems(ctx context.Context, invoiceID uuid.UUID) ([]LineItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, invoice_id, description, hsn_code, quantity,
			unit_price, gst_rate, gst_amount, total, sort_order
		FROM line_items
		WHERE invoice_id = $1
		ORDER BY sort_order`, invoiceID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying line items: %w", err)
	}
	defer rows.Close()

	var items []LineItem
	for rows.Next() {
		var item LineItem
		err := rows.Scan(
			&item.ID, &item.InvoiceID, &item.Description, &item.HSNCode, &item.Quantity,
			&item.UnitPrice, &item.GSTRate, &item.GSTAmount, &item.Total, &item.SortOrder,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning line item: %w", err)
		}
		items = append(items, item)
	}

	return items, nil
}

func (r *Repository) List(ctx context.Context, filter ListFilter) ([]Invoice, int, error) {
	var conditions []string
	var args []interface{}
	argIdx := 1

	conditions = append(conditions, fmt.Sprintf("i.owner_id = $%d", argIdx))
	args = append(args, filter.OwnerID)
	argIdx++

	if filter.Status != nil {
		conditions = append(conditions, fmt.Sprintf("i.status = $%d", argIdx))
		args = append(args, *filter.Status)
		argIdx++
	}

	if filter.CustomerID != nil {
		conditions = append(conditions, fmt.Sprintf("i.customer_id = $%d", argIdx))
		args = append(args, *filter.CustomerID)
		argIdx++
	}

	if filter.From != nil {
		conditions = append(conditions, fmt.Sprintf("i.created_at >= $%d", argIdx))
		args = append(args, *filter.From)
		argIdx++
	}

	if filter.To != nil {
		conditions = append(conditions, fmt.Sprintf("i.created_at <= $%d", argIdx))
		args = append(args, *filter.To)
		argIdx++
	}

	where := strings.Join(conditions, " AND ")

	// Count total
	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM invoices i WHERE %s", where)
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting invoices: %w", err)
	}

	// Fetch page
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}

	query := fmt.Sprintf(`
		SELECT i.id, i.owner_id, i.customer_id, i.invoice_number, i.status, i.gst_type,
			i.subtotal, i.cgst_total, i.sgst_total, i.igst_total, i.total,
			i.amount_in_words, i.pdf_url, i.payment_link_id, i.payment_link_url,
			i.due_date, i.notes, i.reminders_enabled, i.issued_at, i.paid_at,
			i.created_at, i.updated_at,
			c.name
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		WHERE %s
		ORDER BY i.created_at DESC
		LIMIT $%d OFFSET $%d`,
		where, argIdx, argIdx+1,
	)
	args = append(args, limit, filter.Offset)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("querying invoices: %w", err)
	}
	defer rows.Close()

	var invoices []Invoice
	for rows.Next() {
		var inv Invoice
		err := rows.Scan(
			&inv.ID, &inv.OwnerID, &inv.CustomerID, &inv.InvoiceNumber, &inv.Status, &inv.GSTType,
			&inv.Subtotal, &inv.CGSTTotal, &inv.SGSTTotal, &inv.IGSTTotal, &inv.Total,
			&inv.AmountInWords, &inv.PDFURL, &inv.PaymentLinkID, &inv.PaymentLinkURL,
			&inv.DueDate, &inv.Notes, &inv.RemindersEnabled, &inv.IssuedAt, &inv.PaidAt,
			&inv.CreatedAt, &inv.UpdatedAt,
			&inv.CustomerName,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning invoice: %w", err)
		}
		invoices = append(invoices, inv)
	}

	return invoices, total, nil
}

func (r *Repository) UpdateStatus(ctx context.Context, id uuid.UUID, status Status) error {
	_, err := r.db.Exec(ctx,
		`UPDATE invoices SET status = $2 WHERE id = $1`,
		id, status,
	)
	return err
}

func (r *Repository) MarkPaid(ctx context.Context, id uuid.UUID, paidAt time.Time) error {
	_, err := r.db.Exec(ctx,
		`UPDATE invoices SET status = 'paid', paid_at = $2 WHERE id = $1`,
		id, paidAt,
	)
	return err
}

func (r *Repository) UpdatePDFURL(ctx context.Context, id uuid.UUID, pdfURL string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE invoices SET pdf_url = $2 WHERE id = $1`,
		id, pdfURL,
	)
	return err
}

func (r *Repository) UpdatePaymentLink(ctx context.Context, id uuid.UUID, linkID, linkURL string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE invoices SET payment_link_id = $2, payment_link_url = $3 WHERE id = $1`,
		id, linkID, linkURL,
	)
	return err
}

// GetUnpaidOlderThan returns invoices in 'sent' status older than the given duration.
func (r *Repository) GetUnpaidOlderThan(ctx context.Context, since time.Time) ([]Invoice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT i.id, i.owner_id, i.customer_id, i.invoice_number, i.status, i.total,
			i.payment_link_id, i.payment_link_url, i.issued_at, c.name
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id
		WHERE i.status = 'sent' AND i.issued_at < $1
		ORDER BY i.issued_at`, since,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invoices []Invoice
	for rows.Next() {
		var inv Invoice
		err := rows.Scan(
			&inv.ID, &inv.OwnerID, &inv.CustomerID, &inv.InvoiceNumber, &inv.Status, &inv.Total,
			&inv.PaymentLinkID, &inv.PaymentLinkURL, &inv.IssuedAt, &inv.CustomerName,
		)
		if err != nil {
			return nil, err
		}
		invoices = append(invoices, inv)
	}
	return invoices, nil
}

// GetByPaymentLinkID finds an invoice by its Razorpay payment link ID.
func (r *Repository) GetByPaymentLinkID(ctx context.Context, linkID string) (*Invoice, error) {
	inv := &Invoice{}
	err := r.db.QueryRow(ctx, `
		SELECT id, owner_id, customer_id, invoice_number, status, total,
			payment_link_id, payment_link_url
		FROM invoices
		WHERE payment_link_id = $1`, linkID,
	).Scan(
		&inv.ID, &inv.OwnerID, &inv.CustomerID, &inv.InvoiceNumber, &inv.Status, &inv.Total,
		&inv.PaymentLinkID, &inv.PaymentLinkURL,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return inv, nil
}
