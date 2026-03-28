package config

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	// Server
	Port            int           `envconfig:"PORT" default:"8080"`
	ShutdownTimeout time.Duration `envconfig:"SHUTDOWN_TIMEOUT" default:"10s"`

	// Database
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"`

	// WhatsApp Business Cloud API
	WhatsAppToken       string `envconfig:"WHATSAPP_TOKEN" required:"true"`
	WhatsAppVerifyToken string `envconfig:"WHATSAPP_VERIFY_TOKEN" required:"true"`
	WhatsAppPhoneID     string `envconfig:"WHATSAPP_PHONE_ID" required:"true"`
	WhatsAppAPIURL      string `envconfig:"WHATSAPP_API_URL" default:"https://graph.facebook.com/v21.0"`

	// Gemini (Google AI)
	GeminiAPIKey string `envconfig:"GEMINI_API_KEY" required:"true"`
	GeminiModel  string `envconfig:"GEMINI_MODEL" default:"gemini-2.0-flash"`

	// Razorpay
	RazorpayKeyID         string `envconfig:"RAZORPAY_KEY_ID" required:"true"`
	RazorpayKeySecret     string `envconfig:"RAZORPAY_KEY_SECRET" required:"true"`
	RazorpayWebhookSecret string `envconfig:"RAZORPAY_WEBHOOK_SECRET" required:"true"`

	// S3 (PDF storage)
	S3Bucket string `envconfig:"S3_BUCKET" required:"true"`
	S3Region string `envconfig:"S3_REGION" default:"ap-south-1"`

	// JWT
	JWTSecret     string        `envconfig:"JWT_SECRET" required:"true"`
	JWTExpiration time.Duration `envconfig:"JWT_EXPIRATION" default:"168h"`

	// App
	BaseURL string `envconfig:"BASE_URL" default:"http://localhost:8080"`
}

func Load() (*Config, error) {
	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	return &cfg, nil
}
