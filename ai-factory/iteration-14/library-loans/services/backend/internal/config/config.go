package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// APIConfig holds runtime settings for the REST API entrypoint (cmd/api).
type APIConfig struct {
	HTTPAddr        string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	DatabaseURL     Secret
	ReadDatabaseURL Secret
	NATSURL         Secret
	AuthSigningKey  Secret
	EncryptionKEK   Secret
	BlindIndexKey   Secret
	DBMaxConns      int
}

// WorkerConfig holds runtime settings for the async worker entrypoint (cmd/worker).
type WorkerConfig struct {
	ShutdownTimeout          time.Duration
	NATSURL                  Secret
	PatronsWorkerDatabaseURL Secret
	CatalogWorkerDatabaseURL Secret
	LoansWorkerDatabaseURL   Secret
	FinesWorkerDatabaseURL   Secret
	AuditWorkerDatabaseURL   Secret
	DBMaxConns               int
	WorkerBatchSize          int
}

// DLQConfig holds runtime settings for the DLQ operator CLI (cmd/dlq).
type DLQConfig struct {
	DatabaseURL Secret
	NATSURL     Secret
}

// LoadAPIConfig parses and validates cmd/api configuration from environment variables.
// All parse and validation failures are aggregated via errors.Join.
func LoadAPIConfig() (APIConfig, error) {
	var errs []error

	cfg := APIConfig{
		HTTPAddr:        envString(&errs, "HTTP_ADDR", ":8080"),
		ReadTimeout:     envDuration(&errs, "READ_TIMEOUT", 15*time.Second),
		WriteTimeout:    envDuration(&errs, "WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:     envDuration(&errs, "IDLE_TIMEOUT", 60*time.Second),
		ShutdownTimeout: envDuration(&errs, "SHUTDOWN_TIMEOUT", 10*time.Second),
		DatabaseURL:     envRequiredSecret(&errs, "DATABASE_URL"),
		ReadDatabaseURL: envRequiredSecret(&errs, "READ_DATABASE_URL"),
		NATSURL:         envRequiredSecret(&errs, "NATS_URL"),
		AuthSigningKey:  envRequiredSecret(&errs, "AUTH_SIGNING_KEY"),
		EncryptionKEK:   envRequiredBase64Key32(&errs, "ENCRYPTION_KEK"),
		BlindIndexKey:   envRequiredBase64Key32(&errs, "BLIND_INDEX_KEY"),
		DBMaxConns:      envInt(&errs, "DB_MAX_CONNS", 16),
	}

	cfg.validateTuning(&errs)
	if len(errs) > 0 {
		return APIConfig{}, errors.Join(errs...)
	}
	return cfg, nil
}

// Validate checks semantic invariants across all APIConfig fields.
func (c APIConfig) Validate() error {
	var errs []error
	c.validateTuning(&errs)
	if c.DatabaseURL.IsEmpty() {
		errs = append(errs, errors.New("DATABASE_URL: must not be empty"))
	}
	if c.ReadDatabaseURL.IsEmpty() {
		errs = append(errs, errors.New("READ_DATABASE_URL: must not be empty"))
	}
	if c.NATSURL.IsEmpty() {
		errs = append(errs, errors.New("NATS_URL: must not be empty"))
	}
	if c.AuthSigningKey.IsEmpty() {
		errs = append(errs, errors.New("AUTH_SIGNING_KEY: must not be empty"))
	}
	validateBase64Key32(&errs, "ENCRYPTION_KEK", c.EncryptionKEK)
	validateBase64Key32(&errs, "BLIND_INDEX_KEY", c.BlindIndexKey)
	return errors.Join(errs...)
}

func (c APIConfig) validateTuning(errs *[]error) {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		*errs = append(*errs, errors.New("HTTP_ADDR: must not be empty"))
	}
	if c.ReadTimeout <= 0 {
		*errs = append(*errs, errors.New("READ_TIMEOUT: must be > 0"))
	}
	if c.WriteTimeout <= 0 {
		*errs = append(*errs, errors.New("WRITE_TIMEOUT: must be > 0"))
	}
	if c.IdleTimeout <= 0 {
		*errs = append(*errs, errors.New("IDLE_TIMEOUT: must be > 0"))
	}
	if c.ShutdownTimeout <= 0 {
		*errs = append(*errs, errors.New("SHUTDOWN_TIMEOUT: must be > 0"))
	}
	if c.DBMaxConns <= 0 {
		*errs = append(*errs, errors.New("DB_MAX_CONNS: must be > 0"))
	}
}

// LoadWorkerConfig parses and validates cmd/worker configuration from environment variables.
// All parse and validation failures are aggregated via errors.Join.
func LoadWorkerConfig() (WorkerConfig, error) {
	var errs []error

	cfg := WorkerConfig{
		ShutdownTimeout:          envDuration(&errs, "SHUTDOWN_TIMEOUT", 10*time.Second),
		NATSURL:                  envRequiredSecret(&errs, "NATS_URL"),
		PatronsWorkerDatabaseURL: envRequiredSecret(&errs, "PATRONS_WORKER_DATABASE_URL"),
		CatalogWorkerDatabaseURL: envRequiredSecret(&errs, "CATALOG_WORKER_DATABASE_URL"),
		LoansWorkerDatabaseURL:   envRequiredSecret(&errs, "LOANS_WORKER_DATABASE_URL"),
		FinesWorkerDatabaseURL:   envRequiredSecret(&errs, "FINES_WORKER_DATABASE_URL"),
		AuditWorkerDatabaseURL:   envRequiredSecret(&errs, "AUDIT_WORKER_DATABASE_URL"),
		DBMaxConns:               envInt(&errs, "DB_MAX_CONNS", 8),
		WorkerBatchSize:          envInt(&errs, "WORKER_BATCH_SIZE", 64),
	}

	cfg.validateTuning(&errs)
	if len(errs) > 0 {
		return WorkerConfig{}, errors.Join(errs...)
	}
	return cfg, nil
}

// Validate checks semantic invariants across all WorkerConfig fields.
func (c WorkerConfig) Validate() error {
	var errs []error
	c.validateTuning(&errs)
	if c.NATSURL.IsEmpty() {
		errs = append(errs, errors.New("NATS_URL: must not be empty"))
	}
	for name, s := range map[string]Secret{
		"PATRONS_WORKER_DATABASE_URL": c.PatronsWorkerDatabaseURL,
		"CATALOG_WORKER_DATABASE_URL": c.CatalogWorkerDatabaseURL,
		"LOANS_WORKER_DATABASE_URL":   c.LoansWorkerDatabaseURL,
		"FINES_WORKER_DATABASE_URL":   c.FinesWorkerDatabaseURL,
		"AUDIT_WORKER_DATABASE_URL":   c.AuditWorkerDatabaseURL,
	} {
		if s.IsEmpty() {
			errs = append(errs, fmt.Errorf("%s: must not be empty", name))
		}
	}
	return errors.Join(errs...)
}

func (c WorkerConfig) validateTuning(errs *[]error) {
	if c.ShutdownTimeout <= 0 {
		*errs = append(*errs, errors.New("SHUTDOWN_TIMEOUT: must be > 0"))
	}
	if c.DBMaxConns <= 0 {
		*errs = append(*errs, errors.New("DB_MAX_CONNS: must be > 0"))
	}
	if c.WorkerBatchSize <= 0 {
		*errs = append(*errs, errors.New("WORKER_BATCH_SIZE: must be > 0"))
	}
}

// LoadDLQConfig parses and validates cmd/dlq configuration from environment variables.
func LoadDLQConfig() (DLQConfig, error) {
	var errs []error
	cfg := DLQConfig{
		DatabaseURL: envRequiredSecret(&errs, "DATABASE_URL"),
	}
	if raw, ok := os.LookupEnv("NATS_URL"); ok && strings.TrimSpace(raw) != "" {
		cfg.NATSURL = NewSecret(raw)
	}
	if len(errs) > 0 {
		return DLQConfig{}, errors.Join(errs...)
	}
	return cfg, nil
}

// DecodeBase64Key32 decodes a Secret containing a standard base64-encoded 32-byte key.
func DecodeBase64Key32(s Secret) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s.Expose()))
	if err != nil {
		return nil, fmt.Errorf("decode base64 key: %w", err)
	}
	if len(raw) != 32 {
		return nil, fmt.Errorf("expected 32-byte key, got %d bytes", len(raw))
	}
	return raw, nil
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

func envRequiredBase64Key32(errs *[]error, key string) Secret {
	s := envRequiredSecret(errs, key)
	if s.IsEmpty() {
		return s
	}
	validateBase64Key32(errs, key, s)
	return s
}

func validateBase64Key32(errs *[]error, key string, s Secret) {
	if s.IsEmpty() {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return
	}
	if _, err := DecodeBase64Key32(s); err != nil {
		*errs = append(*errs, fmt.Errorf("%s: %w", key, err))
	}
}

func envInt(errs *[]error, key string, def int) int {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid integer %q: %w", key, v, err))
		return def
	}
	return n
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
