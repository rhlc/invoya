package nlp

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

// ParsedInvoice is the structured output from Gemini.
type ParsedInvoice struct {
	CustomerName  *string      `json:"customer_name"`
	CustomerPhone *string      `json:"customer_phone"`
	Items         []ParsedItem `json:"items"`
	GSTInclusive  bool         `json:"gst_inclusive"`
	Notes         *string      `json:"notes"`
	Confidence    float64      `json:"confidence"`
}

type ParsedItem struct {
	Description string   `json:"description"`
	Quantity    float64  `json:"quantity"`
	UnitPrice   float64  `json:"unit_price"`
	GSTRate     *float64 `json:"gst_rate"`
	HSNCode     *string  `json:"hsn_code"`
}

// Parser calls Gemini Flash API for invoice extraction.
type Parser struct {
	apiKey string
	model  string
	http   *http.Client
	logger *slog.Logger
}

func NewParser(apiKey, model string, logger *slog.Logger) *Parser {
	return &Parser{
		apiKey: apiKey,
		model:  model,
		http: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}
}

// ParseText sends a text message to Gemini and returns structured invoice data.
func (p *Parser) ParseText(ctx context.Context, message string) (*ParsedInvoice, error) {
	prompt := fmt.Sprintf(invoiceParsePrompt, message)

	request := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{Text: prompt},
				},
			},
		},
		GenerationConfig: geminiGenerationConfig{
			ResponseMIMEType: "application/json",
			ResponseSchema:   invoiceSchema(),
			Temperature:      floatPtr(0.1),
		},
	}

	return p.call(ctx, request)
}

// ParseAudio sends audio bytes to Gemini for combined STT + invoice extraction.
func (p *Parser) ParseAudio(ctx context.Context, audioData []byte, mimeType string) (*ParsedInvoice, error) {
	request := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{
						InlineData: &geminiInlineData{
							MIMEType: mimeType,
							Data:     audioData,
						},
					},
					{Text: voiceParsePrompt},
				},
			},
		},
		GenerationConfig: geminiGenerationConfig{
			ResponseMIMEType: "application/json",
			ResponseSchema:   invoiceSchema(),
			Temperature:      floatPtr(0.1),
		},
	}

	return p.call(ctx, request)
}

func (p *Parser) call(ctx context.Context, request geminiRequest) (*ParsedInvoice, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		p.model, p.apiKey,
	)

	// Retry up to 2 times with backoff
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * 500 * time.Millisecond
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		result, err := p.doRequest(ctx, url, body)
		if err == nil {
			return result, nil
		}
		lastErr = err
		p.logger.Warn("gemini api attempt failed",
			"attempt", attempt+1,
			"error", err,
		)
	}

	return nil, fmt.Errorf("all gemini attempts failed: %w", lastErr)
}

func (p *Parser) doRequest(ctx context.Context, url string, body []byte) (*ParsedInvoice, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gemini api error (%d): %s", resp.StatusCode, respBody)
	}

	var geminiResp geminiResponse
	if err := json.Unmarshal(respBody, &geminiResp); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	if len(geminiResp.Candidates) == 0 || len(geminiResp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("empty response from gemini")
	}

	text := geminiResp.Candidates[0].Content.Parts[0].Text
	if text == "" {
		return nil, fmt.Errorf("no text in gemini response")
	}

	var invoice ParsedInvoice
	if err := json.Unmarshal([]byte(text), &invoice); err != nil {
		return nil, fmt.Errorf("parsing invoice json: %w (raw: %s)", err, text)
	}

	if len(invoice.Items) == 0 {
		return nil, fmt.Errorf("no items extracted from message")
	}

	return &invoice, nil
}

// Gemini API types

type geminiRequest struct {
	Contents         []geminiContent         `json:"contents"`
	GenerationConfig geminiGenerationConfig  `json:"generationConfig"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text       string             `json:"text,omitempty"`
	InlineData *geminiInlineData  `json:"inlineData,omitempty"`
}

type geminiInlineData struct {
	MIMEType string `json:"mimeType"`
	Data     []byte `json:"data"`
}

type geminiGenerationConfig struct {
	ResponseMIMEType string      `json:"responseMimeType,omitempty"`
	ResponseSchema   interface{} `json:"responseSchema,omitempty"`
	Temperature      *float64    `json:"temperature,omitempty"`
}

type geminiResponse struct {
	Candidates []geminiCandidate `json:"candidates"`
}

type geminiCandidate struct {
	Content geminiContent `json:"content"`
}

func invoiceSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"customer_name":  map[string]interface{}{"type": "string", "nullable": true},
			"customer_phone": map[string]interface{}{"type": "string", "nullable": true},
			"items": map[string]interface{}{
				"type": "array",
				"items": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"description": map[string]interface{}{"type": "string"},
						"quantity":    map[string]interface{}{"type": "number"},
						"unit_price":  map[string]interface{}{"type": "number"},
						"gst_rate":    map[string]interface{}{"type": "number", "nullable": true},
						"hsn_code":    map[string]interface{}{"type": "string", "nullable": true},
					},
					"required": []string{"description", "quantity", "unit_price"},
				},
			},
			"gst_inclusive": map[string]interface{}{"type": "boolean"},
			"notes":         map[string]interface{}{"type": "string", "nullable": true},
			"confidence":    map[string]interface{}{"type": "number"},
		},
		"required": []string{"items", "gst_inclusive", "confidence"},
	}
}

func floatPtr(f float64) *float64 {
	return &f
}
