package bootstrap

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	HTTPAddr            string
	DatabaseURL         string
	NATSURL             string
	ReceptionKEKB64     string
	ConsultationKEKB64  string
	TransitKEKB64       string
	HMACKeyB64          string
	ReceptionStaffToken string
	PrivacyOfficerToken string
	ClinicianToken      string
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// LoadConfigFromEnv loads configuration from process environment variables.
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		HTTPAddr:            envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		NATSURL:             envOrDefault("NATS_URL", "nats://localhost:4222"),
		ReceptionKEKB64:     os.Getenv("CLINIC_RECEPTION_KEK"),
		ConsultationKEKB64:  os.Getenv("CLINIC_CONSULTATION_KEK"),
		TransitKEKB64:       os.Getenv("CLINIC_TRANSIT_KEK"),
		HMACKeyB64:          os.Getenv("CLINIC_HMAC_KEY"),
		ReceptionStaffToken: os.Getenv("CLINIC_RECEPTION_STAFF_TOKEN"),
		PrivacyOfficerToken: os.Getenv("CLINIC_PRIVACY_OFFICER_TOKEN"),
		ClinicianToken:      os.Getenv("CLINIC_CLINICIAN_TOKEN"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.ReceptionKEKB64 == "" || cfg.ConsultationKEKB64 == "" || cfg.TransitKEKB64 == "" || cfg.HMACKeyB64 == "" {
		return Config{}, fmt.Errorf("encryption keys CLINIC_RECEPTION_KEK, CLINIC_CONSULTATION_KEK, CLINIC_TRANSIT_KEK, and CLINIC_HMAC_KEY are required")
	}
	if cfg.ReceptionStaffToken == "" || cfg.PrivacyOfficerToken == "" || cfg.ClinicianToken == "" {
		return Config{}, fmt.Errorf("role tokens CLINIC_RECEPTION_STAFF_TOKEN, CLINIC_PRIVACY_OFFICER_TOKEN, and CLINIC_CLINICIAN_TOKEN are required")
	}
	return cfg, nil
}

// DecodeKey32 decodes a base64-encoded 32-byte key.
func DecodeKey32(name, b64 string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if len(raw) != 32 {
		return nil, fmt.Errorf("%s must decode to exactly 32 bytes (got %d)", name, len(raw))
	}
	return raw, nil
}

// GenerateDevKeyB64 returns a random base64-encoded 32-byte key (used in tests).
func GenerateDevKeyB64() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}
