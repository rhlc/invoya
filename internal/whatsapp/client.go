package whatsapp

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

// Client sends messages via the WhatsApp Business Cloud API.
type Client struct {
	token   string
	phoneID string
	apiURL  string
	http    *http.Client
	logger  *slog.Logger
}

func NewClient(token, phoneID, apiURL string, logger *slog.Logger) *Client {
	return &Client{
		token:   token,
		phoneID: phoneID,
		apiURL:  apiURL,
		http: &http.Client{
			Timeout: 15 * time.Second,
		},
		logger: logger,
	}
}

// SendText sends a plain text message to the given phone number.
func (c *Client) SendText(ctx context.Context, to, body string) error {
	payload := map[string]interface{}{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "text",
		"text": map[string]string{
			"body": body,
		},
	}
	_, err := c.send(ctx, payload)
	return err
}

// SendDocument sends a document (e.g., PDF) via media URL.
func (c *Client) SendDocument(ctx context.Context, to, documentURL, filename, caption string) error {
	payload := map[string]interface{}{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "document",
		"document": map[string]string{
			"link":     documentURL,
			"filename": filename,
			"caption":  caption,
		},
	}
	_, err := c.send(ctx, payload)
	return err
}

// DownloadMedia downloads a media file by its WhatsApp media ID.
// Returns the raw bytes and MIME type.
func (c *Client) DownloadMedia(ctx context.Context, mediaID string) ([]byte, string, error) {
	// Step 1: Get media URL
	url := fmt.Sprintf("%s/%s", c.apiURL, mediaID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("creating media URL request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetching media URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("media URL request failed (%d): %s", resp.StatusCode, body)
	}

	var mediaResp struct {
		URL      string `json:"url"`
		MIMEType string `json:"mime_type"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&mediaResp); err != nil {
		return nil, "", fmt.Errorf("decoding media URL response: %w", err)
	}

	// Step 2: Download the actual media file
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, mediaResp.URL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("creating media download request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err = c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("downloading media: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("media download failed (%d): %s", resp.StatusCode, body)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("reading media data: %w", err)
	}

	return data, mediaResp.MIMEType, nil
}

// MarkRead marks a message as read (blue ticks).
func (c *Client) MarkRead(ctx context.Context, messageID string) error {
	payload := map[string]interface{}{
		"messaging_product": "whatsapp",
		"status":            "read",
		"message_id":        messageID,
	}
	_, err := c.send(ctx, payload)
	return err
}

func (c *Client) send(ctx context.Context, payload map[string]interface{}) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshaling payload: %w", err)
	}

	url := fmt.Sprintf("%s/%s/messages", c.apiURL, c.phoneID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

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
		c.logger.Error("whatsapp api error",
			"status", resp.StatusCode,
			"body", string(respBody),
		)
		return nil, fmt.Errorf("whatsapp api error (%d): %s", resp.StatusCode, respBody)
	}

	return respBody, nil
}
