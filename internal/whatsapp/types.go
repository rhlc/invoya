package whatsapp

import "time"

// Inbound webhook payload from WhatsApp Cloud API.

type WebhookPayload struct {
	Object string  `json:"object"`
	Entry  []Entry `json:"entry"`
}

type Entry struct {
	ID      string   `json:"id"`
	Changes []Change `json:"changes"`
}

type Change struct {
	Value ChangeValue `json:"value"`
	Field string      `json:"field"`
}

type ChangeValue struct {
	MessagingProduct string    `json:"messaging_product"`
	Metadata         Metadata  `json:"metadata"`
	Contacts         []Contact `json:"contacts"`
	Messages         []Message `json:"messages"`
	Statuses         []Status  `json:"statuses"`
}

type Metadata struct {
	DisplayPhoneNumber string `json:"display_phone_number"`
	PhoneNumberID      string `json:"phone_number_id"`
}

type Contact struct {
	Profile ProfileInfo `json:"profile"`
	WaID    string      `json:"wa_id"`
}

type ProfileInfo struct {
	Name string `json:"name"`
}

type Message struct {
	From      string     `json:"from"`
	ID        string     `json:"id"`
	Timestamp string     `json:"timestamp"`
	Type      string     `json:"type"` // text, audio, image, document, interactive, button
	Text      *TextMsg   `json:"text,omitempty"`
	Audio     *MediaMsg  `json:"audio,omitempty"`
	Image     *MediaMsg  `json:"image,omitempty"`
	Document  *MediaMsg  `json:"document,omitempty"`
	Context   *ContextMsg `json:"context,omitempty"`
}

type TextMsg struct {
	Body string `json:"body"`
}

type MediaMsg struct {
	ID       string `json:"id"`
	MIMEType string `json:"mime_type"`
	SHA256   string `json:"sha256"`
	Caption  string `json:"caption,omitempty"`
}

type ContextMsg struct {
	From string `json:"from"`
	ID   string `json:"id"`
}

type Status struct {
	ID          string `json:"id"`
	Status      string `json:"status"` // sent, delivered, read, failed
	Timestamp   string `json:"timestamp"`
	RecipientID string `json:"recipient_id"`
}

// IncomingMessage is a simplified representation of a received message
// used internally after parsing the webhook payload.
type IncomingMessage struct {
	MessageID   string
	From        string // Phone number
	ProfileName string
	Type        string // text, audio
	Text        string // Body for text messages
	AudioID     string // Media ID for voice notes
	AudioMIME   string
	ReceivedAt  time.Time
}
