package customer

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Customer struct {
	ID               uuid.UUID  `json:"id"`
	OwnerID          uuid.UUID  `json:"owner_id"`
	Name             string     `json:"name"`
	Phone            *string    `json:"phone"`
	Email            *string    `json:"email"`
	GSTIN            *string    `json:"gstin"`
	StateCode        *string    `json:"state_code"`
	Address          *string    `json:"address"`
	TotalInvoiced    float64    `json:"total_invoiced"`
	TotalOutstanding float64    `json:"total_outstanding"`
	LastInvoiceAt    *time.Time `json:"last_invoice_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// FindOrCreate looks up a customer by owner + phone (or name if no phone).
// Creates the customer if not found.
func (r *Repository) FindOrCreate(ctx context.Context, ownerID uuid.UUID, name string, phone *string) (*Customer, error) {
	// Try to find by phone first (most reliable match)
	if phone != nil && *phone != "" {
		cust, err := r.findByPhone(ctx, ownerID, *phone)
		if err != nil {
			return nil, err
		}
		if cust != nil {
			// Update name if it changed
			if cust.Name != name {
				r.db.Exec(ctx, `UPDATE customers SET name = $2 WHERE id = $1`, cust.ID, name)
				cust.Name = name
			}
			return cust, nil
		}
	}

	// Try to find by name (fuzzy: case-insensitive exact match)
	cust, err := r.findByName(ctx, ownerID, name)
	if err != nil {
		return nil, err
	}
	if cust != nil {
		return cust, nil
	}

	// Create new customer
	cust = &Customer{
		ID:      uuid.New(),
		OwnerID: ownerID,
		Name:    name,
		Phone:   phone,
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO customers (id, owner_id, name, phone)
		VALUES ($1, $2, $3, $4)`,
		cust.ID, cust.OwnerID, cust.Name, cust.Phone,
	)
	if err != nil {
		return nil, fmt.Errorf("creating customer: %w", err)
	}

	return cust, nil
}

func (r *Repository) findByPhone(ctx context.Context, ownerID uuid.UUID, phone string) (*Customer, error) {
	cust := &Customer{}
	err := r.db.QueryRow(ctx, `
		SELECT id, owner_id, name, phone, email, gstin, state_code, address,
			total_invoiced, total_outstanding, last_invoice_at, created_at, updated_at
		FROM customers
		WHERE owner_id = $1 AND phone = $2`,
		ownerID, phone,
	).Scan(
		&cust.ID, &cust.OwnerID, &cust.Name, &cust.Phone, &cust.Email, &cust.GSTIN,
		&cust.StateCode, &cust.Address, &cust.TotalInvoiced, &cust.TotalOutstanding,
		&cust.LastInvoiceAt, &cust.CreatedAt, &cust.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding customer by phone: %w", err)
	}
	return cust, nil
}

func (r *Repository) findByName(ctx context.Context, ownerID uuid.UUID, name string) (*Customer, error) {
	cust := &Customer{}
	err := r.db.QueryRow(ctx, `
		SELECT id, owner_id, name, phone, email, gstin, state_code, address,
			total_invoiced, total_outstanding, last_invoice_at, created_at, updated_at
		FROM customers
		WHERE owner_id = $1 AND lower(name) = lower($2)`,
		ownerID, name,
	).Scan(
		&cust.ID, &cust.OwnerID, &cust.Name, &cust.Phone, &cust.Email, &cust.GSTIN,
		&cust.StateCode, &cust.Address, &cust.TotalInvoiced, &cust.TotalOutstanding,
		&cust.LastInvoiceAt, &cust.CreatedAt, &cust.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding customer by name: %w", err)
	}
	return cust, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*Customer, error) {
	cust := &Customer{}
	err := r.db.QueryRow(ctx, `
		SELECT id, owner_id, name, phone, email, gstin, state_code, address,
			total_invoiced, total_outstanding, last_invoice_at, created_at, updated_at
		FROM customers WHERE id = $1`, id,
	).Scan(
		&cust.ID, &cust.OwnerID, &cust.Name, &cust.Phone, &cust.Email, &cust.GSTIN,
		&cust.StateCode, &cust.Address, &cust.TotalInvoiced, &cust.TotalOutstanding,
		&cust.LastInvoiceAt, &cust.CreatedAt, &cust.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("getting customer: %w", err)
	}
	return cust, nil
}

// ListByOwner returns all customers for an owner.
func (r *Repository) ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]Customer, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, owner_id, name, phone, email, gstin, state_code, address,
			total_invoiced, total_outstanding, last_invoice_at, created_at, updated_at
		FROM customers
		WHERE owner_id = $1
		ORDER BY last_invoice_at DESC NULLS LAST, name`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var customers []Customer
	for rows.Next() {
		var c Customer
		err := rows.Scan(
			&c.ID, &c.OwnerID, &c.Name, &c.Phone, &c.Email, &c.GSTIN,
			&c.StateCode, &c.Address, &c.TotalInvoiced, &c.TotalOutstanding,
			&c.LastInvoiceAt, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		customers = append(customers, c)
	}
	return customers, nil
}

// UpdateTotals recalculates a customer's total_invoiced and total_outstanding from invoices.
func (r *Repository) UpdateTotals(ctx context.Context, customerID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE customers SET
			total_invoiced = COALESCE((SELECT SUM(total) FROM invoices WHERE customer_id = $1 AND status != 'cancelled'), 0),
			total_outstanding = COALESCE((SELECT SUM(total) FROM invoices WHERE customer_id = $1 AND status IN ('sent', 'overdue')), 0),
			last_invoice_at = (SELECT MAX(issued_at) FROM invoices WHERE customer_id = $1)
		WHERE id = $1`,
		customerID,
	)
	return err
}
