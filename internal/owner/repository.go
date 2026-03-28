package owner

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Owner struct {
	ID                uuid.UUID `json:"id"`
	Phone             string    `json:"phone"`
	BusinessName      string    `json:"business_name"`
	GSTIN             *string   `json:"gstin"`
	Address           string    `json:"address"`
	StateCode         *string   `json:"state_code"`
	LogoURL           *string   `json:"logo_url"`
	BankName          *string   `json:"bank_name"`
	BankAccountNumber *string   `json:"bank_account_number"`
	BankIFSC          *string   `json:"bank_ifsc"`
	Plan              string    `json:"plan"`
	OnboardingDone    bool      `json:"onboarding_complete"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetByPhone(ctx context.Context, phone string) (*Owner, error) {
	o := &Owner{}
	err := r.db.QueryRow(ctx, `
		SELECT id, phone, business_name, gstin, address, state_code, logo_url,
			bank_name, bank_account_number, bank_ifsc, plan,
			onboarding_complete, created_at, updated_at
		FROM owners WHERE phone = $1`, phone,
	).Scan(
		&o.ID, &o.Phone, &o.BusinessName, &o.GSTIN, &o.Address, &o.StateCode, &o.LogoURL,
		&o.BankName, &o.BankAccountNumber, &o.BankIFSC, &o.Plan,
		&o.OnboardingDone, &o.CreatedAt, &o.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("getting owner by phone: %w", err)
	}
	return o, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*Owner, error) {
	o := &Owner{}
	err := r.db.QueryRow(ctx, `
		SELECT id, phone, business_name, gstin, address, state_code, logo_url,
			bank_name, bank_account_number, bank_ifsc, plan,
			onboarding_complete, created_at, updated_at
		FROM owners WHERE id = $1`, id,
	).Scan(
		&o.ID, &o.Phone, &o.BusinessName, &o.GSTIN, &o.Address, &o.StateCode, &o.LogoURL,
		&o.BankName, &o.BankAccountNumber, &o.BankIFSC, &o.Plan,
		&o.OnboardingDone, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("getting owner: %w", err)
	}
	return o, nil
}

func (r *Repository) Update(ctx context.Context, o *Owner) error {
	_, err := r.db.Exec(ctx, `
		UPDATE owners SET
			business_name = $2, gstin = $3, address = $4, state_code = $5,
			logo_url = $6, bank_name = $7, bank_account_number = $8, bank_ifsc = $9,
			onboarding_complete = $10
		WHERE id = $1`,
		o.ID, o.BusinessName, o.GSTIN, o.Address, o.StateCode,
		o.LogoURL, o.BankName, o.BankAccountNumber, o.BankIFSC,
		o.OnboardingDone,
	)
	return err
}
