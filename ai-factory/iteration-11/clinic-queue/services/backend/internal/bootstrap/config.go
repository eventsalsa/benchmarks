package bootstrap

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

// Config holds runtime configuration for clinic-queue.
type Config struct {
	Port              string
	DatabaseURL       string
	NATSURL           string
	KEKID             string
	KEKKey            []byte
	HMACSecret        []byte
	ReceptionistToken string
	ClinicianToken    string
	DPOToken          string
}

// LoadConfigFromEnv loads configuration from environment variables with safe local defaults.
func LoadConfigFromEnv() (Config, error) {
	port := envOr("PORT", "8080")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	natsURL := envOr("NATS_URL", "nats://127.0.0.1:4222")
	kekID := envOr("CLINIC_KEK_ID", "local-kek-v1")

	kekKey, err := decodeKeyOrRandom(os.Getenv("CLINIC_KEK_KEY"), 32)
	if err != nil {
		return Config{}, fmt.Errorf("invalid CLINIC_KEK_KEY: %w", err)
	}
	hmacSecret, err := decodeKeyOrRandom(os.Getenv("CLINIC_HMAC_SECRET"), 32)
	if err != nil {
		return Config{}, fmt.Errorf("invalid CLINIC_HMAC_SECRET: %w", err)
	}

	return Config{
		Port:              port,
		DatabaseURL:       dbURL,
		NATSURL:           natsURL,
		KEKID:             kekID,
		KEKKey:            kekKey,
		HMACSecret:        hmacSecret,
		ReceptionistToken: os.Getenv("CLINIC_RECEPTIONIST_TOKEN"),
		ClinicianToken:    os.Getenv("CLINIC_CLINICIAN_TOKEN"),
		DPOToken:          os.Getenv("CLINIC_DPO_TOKEN"),
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func decodeKeyOrRandom(b64 string, size int) ([]byte, error) {
	if b64 == "" {
		buf := make([]byte, size)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		return buf, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	if len(decoded) != size {
		return nil, fmt.Errorf("expected %d bytes, got %d", size, len(decoded))
	}
	return decoded, nil
}
