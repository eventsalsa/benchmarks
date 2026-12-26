package bootstrap

import (
	"fmt"
	"os"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	HTTPAddr             string
	DatabaseURL          string
	NATSURL              string
	APIAuthToken         string
	PaymentWebhookSecret string
	KEKID                string
	KEKBase64            string
}

// LoadConfig reads runtime configuration from environment variables.
func LoadConfig() (Config, error) {
	cfg := Config{
		HTTPAddr:             envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		NATSURL:              envOrDefault("NATS_URL", "nats://127.0.0.1:18502"),
		APIAuthToken:         os.Getenv("API_AUTH_TOKEN"),
		PaymentWebhookSecret: os.Getenv("PAYMENT_WEBHOOK_SECRET"),
		KEKID:                envOrDefault("TREASURY_KEK_ID", "local-kek-v1"),
		KEKBase64:            os.Getenv("TREASURY_KEK_BASE64"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.KEKBase64 == "" {
		return Config{}, fmt.Errorf("TREASURY_KEK_BASE64 is required")
	}
	return cfg, nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
