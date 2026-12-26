package bootstrap

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL           string
	NatsURL               string
	HTTPAddr              string
	APIToken              string
	PatronKEKID           string
	PatronKEK             []byte
	PatronEmailHMACSecret []byte
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func decodeBase64Key(envName string, minBytes int) ([]byte, error) {
	raw := os.Getenv(envName)
	if raw == "" {
		return nil, fmt.Errorf("%s is required", envName)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", envName, err)
	}
	if len(key) < minBytes {
		return nil, fmt.Errorf("%s must decode to at least %d bytes", envName, minBytes)
	}
	return key, nil
}

func LoadConfig(requireHTTP bool) (Config, error) {
	cfg := Config{
		DatabaseURL: envOrDefault("DATABASE_URL", ""),
		NatsURL:     envOrDefault("NATS_URL", "nats://127.0.0.1:4222"),
		HTTPAddr:    envOrDefault("HTTP_ADDR", ":8080"),
		APIToken:    envOrDefault("API_TOKEN", ""),
		PatronKEKID: envOrDefault("PATRON_KEK_ID", "local-v1"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if requireHTTP && cfg.APIToken == "" {
		return Config{}, fmt.Errorf("API_TOKEN is required")
	}
	var err error
	if cfg.PatronKEK, err = decodeBase64Key("PATRON_KEK_BASE64", 32); err != nil {
		return Config{}, err
	}
	if cfg.PatronEmailHMACSecret, err = decodeBase64Key("PATRON_EMAIL_HMAC_SECRET_BASE64", 32); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// RandomKeyBase64 returns a cryptographically random 32-byte key encoded in base64.
// Intended for tests and ephemeral local dev fixtures only.
func RandomKeyBase64() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}
