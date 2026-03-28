package invoice

import (
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusConfirmed Status = "confirmed"
	StatusSent      Status = "sent"
	StatusViewed    Status = "viewed"
	StatusPaid      Status = "paid"
	StatusOverdue   Status = "overdue"
	StatusCancelled Status = "cancelled"
)

type GSTType string

const (
	GSTIntraState GSTType = "intra_state"
	GSTInterState GSTType = "inter_state"
	GSTExempt     GSTType = "exempt"
)

type Invoice struct {
	ID               uuid.UUID  `json:"id"`
	OwnerID          uuid.UUID  `json:"owner_id"`
	CustomerID       uuid.UUID  `json:"customer_id"`
	InvoiceNumber    string     `json:"invoice_number"`
	Status           Status     `json:"status"`
	GSTType          GSTType    `json:"gst_type"`
	Subtotal         float64    `json:"subtotal"`
	CGSTTotal        float64    `json:"cgst_total"`
	SGSTTotal        float64    `json:"sgst_total"`
	IGSTTotal        float64    `json:"igst_total"`
	Total            float64    `json:"total"`
	AmountInWords    string     `json:"amount_in_words"`
	PDFURL           *string    `json:"pdf_url"`
	PaymentLinkID    *string    `json:"payment_link_id"`
	PaymentLinkURL   *string    `json:"payment_link_url"`
	DueDate          *time.Time `json:"due_date"`
	Notes            *string    `json:"notes"`
	RemindersEnabled bool       `json:"reminders_enabled"`
	IssuedAt         *time.Time `json:"issued_at"`
	PaidAt           *time.Time `json:"paid_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	// Joined data
	LineItems    []LineItem `json:"line_items,omitempty"`
	CustomerName string     `json:"customer_name,omitempty"`
}

type LineItem struct {
	ID          uuid.UUID `json:"id"`
	InvoiceID   uuid.UUID `json:"invoice_id"`
	Description string    `json:"description"`
	HSNCode     *string   `json:"hsn_code"`
	Quantity    float64   `json:"quantity"`
	UnitPrice   float64   `json:"unit_price"`
	GSTRate     float64   `json:"gst_rate"`
	GSTAmount   float64   `json:"gst_amount"`
	Total       float64   `json:"total"`
	SortOrder   int       `json:"sort_order"`
}

type ListFilter struct {
	OwnerID    uuid.UUID
	Status     *Status
	CustomerID *uuid.UUID
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}
