package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	maxKEKCacheTTL   = 10 * time.Second
	minSecretKeySize = 32
)

// ServerConfig holds runtime settings for the unified cmd/server entrypoint.
// Migration credentials (app_migrator) are intentionally excluded.
type ServerConfig struct {
	HTTPAddr               string
	ReadTimeout            time.Duration
	ShutdownTimeout        time.Duration
	AppRWDBURL             Secret
	AppRODBURL             Secret
	ReceptionWorkerDBURL   Secret
	ConsultationsWorkerURL Secret
	NATSURL                Secret
	KEKRingJSON            Secret
	CurrentKEKID           string
	KEKCacheTTL            time.Duration
	BlindIndexKey          Secret
	KioskCredentialHashKey Secret
	JWTSigningKey          Secret
	JWTIssuer              string
	JWTAudience            string
}

// DLQConfig holds runtime settings for the cmd/dlq operator CLI.
type DLQConfig struct {
	DatabaseURL Secret
	NATSURL     Secret
}

// LoadServer parses and validates ServerConfig from environment variables.
// All parse and validation failures are aggregated via errors.Join.
func LoadServer() (ServerConfig, error) {
	var errs []error

	cfg := ServerConfig{
		HTTPAddr:               envString(&errs, "HTTP_ADDR", ":8080"),
		ReadTimeout:            envDuration(&errs, "READ_TIMEOUT", 15*time.Second),
		ShutdownTimeout:        envDuration(&errs, "SHUTDOWN_TIMEOUT", 10*time.Second),
		AppRWDBURL:             envRequiredSecret(&errs, "APP_RW_DATABASE_URL"),
		AppRODBURL:             envRequiredSecret(&errs, "APP_RO_DATABASE_URL"),
		ReceptionWorkerDBURL:   envRequiredSecret(&errs, "RECEPTION_WORKER_DATABASE_URL"),
		ConsultationsWorkerURL: envRequiredSecret(&errs, "CONSULTATIONS_WORKER_DATABASE_URL"),
		NATSURL:                envRequiredSecret(&errs, "NATS_URL"),
		KEKRingJSON:            envRequiredSecret(&errs, "KEK_RING_JSON"),
		CurrentKEKID:           envRequiredString(&errs, "CURRENT_KEK_ID"),
		KEKCacheTTL:            envDuration(&errs, "KEK_CACHE_TTL", 10*time.Second),
		BlindIndexKey:          envRequiredSecret(&errs, "BLIND_INDEX_KEY"),
		KioskCredentialHashKey: envRequiredSecret(&errs, "KIOSK_CREDENTIAL_HASH_KEY"),
		JWTSigningKey:          envRequiredSecret(&errs, "JWT_SIGNING_KEY"),
		JWTIssuer:              envString(&errs, "JWT_ISSUER", "clinic-queue"),
		JWTAudience:            envString(&errs, "JWT_AUDIENCE", "clinic-queue-api"),
	}

	if err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return ServerConfig{}, errors.Join(errs...)
	}
	return cfg, nil
}

// Validate checks semantic invariants across all ServerConfig fields.
func (c ServerConfig) Validate() error {
	var errs []error
	if strings.TrimSpace(c.HTTPAddr) == "" {
		errs = append(errs, errors.New("HTTP_ADDR: must not be empty"))
	}
	if c.ReadTimeout <= 0 {
		errs = append(errs, errors.New("READ_TIMEOUT: must be > 0"))
	}
	if c.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT: must be > 0"))
	}
	if c.AppRWDBURL.IsEmpty() {
		errs = append(errs, errors.New("APP_RW_DATABASE_URL: must not be empty"))
	}
	if c.AppRODBURL.IsEmpty() {
		errs = append(errs, errors.New("APP_RO_DATABASE_URL: must not be empty"))
	}
	if c.ReceptionWorkerDBURL.IsEmpty() {
		errs = append(errs, errors.New("RECEPTION_WORKER_DATABASE_URL: must not be empty"))
	}
	if c.ConsultationsWorkerURL.IsEmpty() {
		errs = append(errs, errors.New("CONSULTATIONS_WORKER_DATABASE_URL: must not be empty"))
	}
	if c.NATSURL.IsEmpty() {
		errs = append(errs, errors.New("NATS_URL: must not be empty"))
	}
	if c.KEKCacheTTL <= 0 || c.KEKCacheTTL > maxKEKCacheTTL {
		errs = append(errs, fmt.Errorf("KEK_CACHE_TTL: must be > 0 and <= %s", maxKEKCacheTTL))
	}
	if strings.TrimSpace(c.JWTIssuer) == "" {
		errs = append(errs, errors.New("JWT_ISSUER: must not be empty"))
	}
	if strings.TrimSpace(c.JWTAudience) == "" {
		errs = append(errs, errors.New("JWT_AUDIENCE: must not be empty"))
	}
	if !c.KEKRingJSON.IsEmpty() && strings.TrimSpace(c.CurrentKEKID) != "" {
		if _, err := c.ParseKEKRing(); err != nil {
			errs = append(errs, err)
		}
	}
	if !c.BlindIndexKey.IsEmpty() {
		if _, err := c.ParseBlindIndexKey(); err != nil {
			errs = append(errs, err)
		}
	}
	if !c.KioskCredentialHashKey.IsEmpty() {
		if _, err := c.ParseKioskCredentialHashKey(); err != nil {
			errs = append(errs, err)
		}
	}
	if !c.JWTSigningKey.IsEmpty() && len(c.JWTSigningKey.Expose()) < minSecretKeySize {
		errs = append(errs, fmt.Errorf("JWT_SIGNING_KEY: must be at least %d bytes", minSecretKeySize))
	}
	return errors.Join(errs...)
}

// ParseKEKRing decodes KEK_RING_JSON (map of kek_id -> base64 32-byte key) and verifies CURRENT_KEK_ID exists.
func (c ServerConfig) ParseKEKRing() (map[string][]byte, error) {
	var encoded map[string]string
	if err := json.Unmarshal([]byte(c.KEKRingJSON.Expose()), &encoded); err != nil {
		return nil, fmt.Errorf("KEK_RING_JSON: invalid JSON map: %w", err)
	}
	if len(encoded) == 0 {
		return nil, errors.New("KEK_RING_JSON: must contain at least one key")
	}
	keys := make(map[string][]byte, len(encoded))
	for id, b64 := range encoded {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("KEK_RING_JSON: empty key id")
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil {
			return nil, fmt.Errorf("KEK_RING_JSON[%s]: invalid base64", id)
		}
		if len(raw) != minSecretKeySize {
			return nil, fmt.Errorf("KEK_RING_JSON[%s]: expected %d-byte key, got %d", id, minSecretKeySize, len(raw))
		}
		keys[id] = raw
	}
	if _, ok := keys[c.CurrentKEKID]; !ok {
		return nil, fmt.Errorf("CURRENT_KEK_ID %q is not present in KEK_RING_JSON", c.CurrentKEKID)
	}
	return keys, nil
}

// ParseBlindIndexKey decodes BLIND_INDEX_KEY as standard base64 and enforces >= 32 bytes.
func (c ServerConfig) ParseBlindIndexKey() ([]byte, error) {
	return decodeMinSecretKey(c.BlindIndexKey, "BLIND_INDEX_KEY")
}

// ParseKioskCredentialHashKey decodes KIOSK_CREDENTIAL_HASH_KEY as standard base64 and enforces >= 32 bytes.
func (c ServerConfig) ParseKioskCredentialHashKey() ([]byte, error) {
	return decodeMinSecretKey(c.KioskCredentialHashKey, "KIOSK_CREDENTIAL_HASH_KEY")
}

func decodeMinSecretKey(s Secret, envName string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s.Expose()))
	if err != nil {
		return nil, fmt.Errorf("%s: must be valid standard base64", envName)
	}
	if len(raw) < minSecretKeySize {
		return nil, fmt.Errorf("%s: must decode to at least %d bytes", envName, minSecretKeySize)
	}
	return raw, nil
}

// LoadDLQ parses and validates DLQConfig from environment variables.
func LoadDLQ() (DLQConfig, error) {
	var errs []error

	cfg := DLQConfig{
		DatabaseURL: envRequiredSecret(&errs, "DATABASE_URL"),
		NATSURL:     envRequiredSecret(&errs, "NATS_URL"),
	}
	if len(errs) > 0 {
		return DLQConfig{}, errors.Join(errs...)
	}
	return cfg, nil
}

// Validate checks semantic invariants across all DLQConfig fields.
func (c DLQConfig) Validate() error {
	var errs []error
	if c.DatabaseURL.IsEmpty() {
		errs = append(errs, errors.New("DATABASE_URL: must not be empty"))
	}
	if c.NATSURL.IsEmpty() {
		errs = append(errs, errors.New("NATS_URL: must not be empty"))
	}
	return errors.Join(errs...)
}

func envString(errs *[]error, key, def string) string {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return def
	}
	return v
}

func envRequiredString(errs *[]error, key string) string {
	raw, ok := os.LookupEnv(key)
	if !ok {
		*errs = append(*errs, fmt.Errorf("%s: required environment variable is not set", key))
		return ""
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return ""
	}
	return v
}

func envRequiredSecret(errs *[]error, key string) Secret {
	raw, ok := os.LookupEnv(key)
	if !ok {
		*errs = append(*errs, fmt.Errorf("%s: required environment variable is not set", key))
		return Secret{}
	}
	if strings.TrimSpace(raw) == "" {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return Secret{}
	}
	return NewSecret(raw)
}

func envDuration(errs *[]error, key string, def time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid duration %q: %w", key, v, err))
		return def
	}
	return d
}
