// Package bootstrap composes persistence, encryption, CQRS buses, consumers, and NATS JetStream wiring.
package bootstrap

import (
	"encoding/base64"
	"fmt"
	"os"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	DatabaseURL       string
	NATSURL           string
	HTTPAddr          string
	MasterKey         []byte
	BlindIndexKey     []byte
	ReceptionistToken string
	ClinicianToken    string
	KioskToken        string
}

// LoadConfigFromEnv loads Config from environment variables and validates required secrets.
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		DatabaseURL:       getenvDefault("DATABASE_URL", "postgres://clinic:clinic@127.0.0.1:18432/clinic_queue?sslmode=disable"),
		NATSURL:           getenvDefault("NATS_URL", "nats://127.0.0.1:18422"),
		HTTPAddr:          getenvDefault("HTTP_ADDR", "127.0.0.1:18400"),
		ReceptionistToken: os.Getenv("CLINIC_QUEUE_RECEPTIONIST_TOKEN"),
		ClinicianToken:    os.Getenv("CLINIC_QUEUE_CLINICIAN_TOKEN"),
		KioskToken:        os.Getenv("CLINIC_QUEUE_KIOSK_TOKEN"),
	}

	masterB64 := os.Getenv("CLINIC_QUEUE_MASTER_KEY_BASE64")
	if masterB64 == "" {
		return Config{}, fmt.Errorf("CLINIC_QUEUE_MASTER_KEY_BASE64 is required")
	}
	masterKey, err := base64.StdEncoding.DecodeString(masterB64)
	if err != nil || len(masterKey) != 32 {
		return Config{}, fmt.Errorf("CLINIC_QUEUE_MASTER_KEY_BASE64 must be base64-encoded 32 bytes")
	}
	cfg.MasterKey = masterKey

	bidxB64 := os.Getenv("CLINIC_QUEUE_BLIND_INDEX_KEY_BASE64")
	if bidxB64 == "" {
		return Config{}, fmt.Errorf("CLINIC_QUEUE_BLIND_INDEX_KEY_BASE64 is required")
	}
	bidxKey, err := base64.StdEncoding.DecodeString(bidxB64)
	if err != nil || len(bidxKey) < 16 {
		return Config{}, fmt.Errorf("CLINIC_QUEUE_BLIND_INDEX_KEY_BASE64 must be base64-encoded >=16 bytes")
	}
	cfg.BlindIndexKey = bidxKey

	if cfg.ReceptionistToken == "" || cfg.ClinicianToken == "" || cfg.KioskToken == "" {
		return Config{}, fmt.Errorf("CLINIC_QUEUE_RECEPTIONIST_TOKEN, CLINIC_QUEUE_CLINICIAN_TOKEN, and CLINIC_QUEUE_KIOSK_TOKEN are required")
	}
	return cfg, nil
}

func getenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
