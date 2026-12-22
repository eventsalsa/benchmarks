package bootstrap

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// APIToken describes one bearer credential and its authorized roles.
type APIToken struct {
	Token   string
	Subject string
	Roles   []string
}

// Config holds all operational configuration for the unified server.
type Config struct {
	DatabaseURL        string
	HTTPAddr           string
	AutoMigrate        bool
	DataKEKActiveID    string
	DataKEKs           map[string][]byte
	TransitKEKActiveID string
	TransitKEKs        map[string][]byte
	HMACSecret         string
	Tokens             []APIToken
	PollInterval       time.Duration
	ConsumerBatchSize  int
}

const (
	defaultDataKEKB64    = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="
	defaultTransitKEKB64 = "ZmVkY2JhOTg3NjU0MzIxMGZlZGNiYTk4NzY1NDMyMTA="
)

// LoadConfig reads server configuration from environment variables with local development defaults.
func LoadConfig() (Config, error) {
	dataKEKs, err := loadKEKs("CLINIC_DATA_KEKS", "clinic-data-kek-2026", defaultDataKEKB64)
	if err != nil {
		return Config{}, err
	}
	transitKEKs, err := loadKEKs("CLINIC_TRANSIT_KEKS", "reception-transit-kek-2026", defaultTransitKEKB64)
	if err != nil {
		return Config{}, err
	}
	dataActive := envOr("CLINIC_DATA_KEK_ACTIVE_ID", "clinic-data-kek-2026")
	if _, ok := dataKEKs[dataActive]; !ok {
		return Config{}, fmt.Errorf("active data KEK %q is not configured", dataActive)
	}
	transitActive := envOr("CLINIC_TRANSIT_KEK_ACTIVE_ID", "reception-transit-kek-2026")
	if _, ok := transitKEKs[transitActive]; !ok {
		return Config{}, fmt.Errorf("active transit KEK %q is not configured", transitActive)
	}
	return Config{
		DatabaseURL:        envOr("CLINIC_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/clinic?sslmode=disable"),
		HTTPAddr:           envOr("CLINIC_HTTP_ADDR", ":8080"),
		AutoMigrate:        envBool("CLINIC_AUTO_MIGRATE", true),
		DataKEKActiveID:    dataActive,
		DataKEKs:           dataKEKs,
		TransitKEKActiveID: transitActive,
		TransitKEKs:        transitKEKs,
		HMACSecret:         envOr("CLINIC_HMAC_SECRET", "dev-clinic-hmac-secret-change-me"),
		Tokens: []APIToken{
			{Token: envOr("CLINIC_RECEPTIONIST_TOKEN", "dev-receptionist-token"), Subject: "receptionist-1", Roles: []string{"receptionist"}},
			{Token: envOr("CLINIC_CLINICIAN_TOKEN", "dev-clinician-token"), Subject: "clinician-1", Roles: []string{"clinician"}},
			{Token: envOr("CLINIC_ADMIN_TOKEN", "dev-admin-token"), Subject: "admin-1", Roles: []string{"admin"}},
		},
		PollInterval:      envDuration("CLINIC_CONSUMER_POLL_INTERVAL", 200*time.Millisecond),
		ConsumerBatchSize: 100,
	}, nil
}

func loadKEKs(envName, defaultID, defaultB64 string) (map[string][]byte, error) {
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		key, err := base64.StdEncoding.DecodeString(defaultB64)
		if err != nil {
			return nil, err
		}
		return map[string][]byte{defaultID: key}, nil
	}
	var encoded map[string]string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil {
		return nil, fmt.Errorf("parse %s: %w", envName, err)
	}
	keys := make(map[string][]byte, len(encoded))
	for id, b64 := range encoded {
		key, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, fmt.Errorf("decode KEK %s from %s: %w", id, envName, err)
		}
		keys[id] = key
	}
	return keys, nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envDuration(name string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(name string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	if value == "" {
		return fallback
	}
	return value == "true" || value == "1" || value == "yes"
}
