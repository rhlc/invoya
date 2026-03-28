package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const razorpayBaseURL = "https://api.razorpay.com/v1"

// PaymentLink represents a Razorpay payment link.
type PaymentLink struct {
	ID       string `json:"id"`
	ShortURL string `json:"short_url"`
	Status   string `json:"status"`
}

// RazorpayClient interacts with the Razorpay API.
type RazorpayClient struct {
	keyID     string
	keySecret string
	http      *http.Client
	logger    *slog.Logger
}

func NewRazorpayClient(keyID, keySecret string, logger *slog.Logger) *RazorpayClient {
	return &RazorpayClient{
		keyID:     keyID,
		keySecret: keySecret,
		http: &http.Client{
			Timeout: 15 * time.Second,
		},
		logger: logger,
	}
}

// CreatePaymentLink creates a Razorpay payment link for an invoice.
func (c *RazorpayClient) CreatePaymentLink(ctx context.Context, amount float64, description, customerName, customerPhone, invoiceID, invoiceNumber string) (*PaymentLink, error) {
	// Amount in paise
	amountPaise := int64(amount * 100)

	payload := map[string]interface{}{
		"amount":      amountPaise,
		"currency":    "INR",
		"description": fmt.Sprintf("Invoice %s", invoiceNumber),
		"customer": map[string]string{
			"name":    customerName,
			"contact": customerPhone,
		},
		"notify": map[string]bool{
			"sms":   false,
			"email": false,
		},
		"reminder_enable": false,
		"expire_by":       time.Now().AddDate(0, 0, 30).Unix(),
		"notes": map[string]string{
			"invoice_id":     invoiceID,
			"invoice_number": invoiceNumber,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshaling payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, razorpayBaseURL+"/payment_links", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.SetBasicAuth(c.keyID, c.keySecret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("razorpay error (%d): %s", resp.StatusCode, respBody)
	}

	var link PaymentLink
	if err := json.Unmarshal(respBody, &link); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return &link, nil
}

// FetchPaymentLink retrieves a payment link by ID (for reconciliation).
func (c *RazorpayClient) FetchPaymentLink(ctx context.Context, linkID string) (*PaymentLink, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/payment_links/%s", razorpayBaseURL, linkID), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.keyID, c.keySecret)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var link PaymentLink
	if err := json.NewDecoder(resp.Body).Decode(&link); err != nil {
		return nil, err
	}

	return &link, nil
}
