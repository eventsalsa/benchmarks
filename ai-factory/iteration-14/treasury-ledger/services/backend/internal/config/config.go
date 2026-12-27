package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr           = ":8080"
	defaultLogLevel           = "info"
	defaultAPIPoolMaxConns    = 12
	defaultWorkerPoolMaxConns = 10
	defaultIdleInTxTimeout    = 10 * time.Second
	defaultShutdownTimeout    = 10 * time.Second
	defaultApprovalThreshold  = int64(1_000_000)
	requiredKEKBytes          = 32
)

// ServerConfig holds validated runtime settings for cmd/server.
type ServerConfig struct {
	HTTPAddr                       string
	LogLevel                       slog.Level
	AppRWDatabaseURL               Secret
	AppRODatabaseURL               Secret
	NATSURL                        string
	AuthJWTPublicKeyPEM            Secret
	AuthJWTPublicKey               ed25519.PublicKey
	PaymentWebhookSecret           Secret
	EncryptionKEKID                string
	EncryptionKeys                 map[string][]byte
	APIPoolMaxConns                int32
	IdleInTxTimeout                time.Duration
	ShutdownTimeout                time.Duration
	TransferSnapshotEvery          int64
	AccountSnapshotEvery           int64
	EntrySnapshotEvery             int64
	TransferApprovalThresholdMinor int64
}

// WorkerConfig holds validated runtime settings for cmd/worker.
type WorkerConfig struct {
	LogLevel                 slog.Level
	TransfersWorkerDBURL     Secret
	LedgerWorkerDBURL        Secret
	NATSURL                  string
	EncryptionKEKID          string
	EncryptionKeys           map[string][]byte
	PaymentProviderURL       string
	WorkerPoolMaxConns       int32
	IdleInTxTimeout          time.Duration
	TransferSnapshotEvery    int64
	AccountSnapshotEvery     int64
	EntrySnapshotEvery       int64
	PaymentProviderTimeout   time.Duration
	ConsumerMaxRetries       int
	WatermillMaxRetries      int
	ConsumerReadinessTimeout time.Duration
}

// MigrateConfig holds validated settings for cmd/migrate (never loaded by api/worker).
type MigrateConfig struct {
	LogLevel               slog.Level
	AppMigratorDatabaseURL Secret
}

// DLQConfig holds validated settings for cmd/dlq.
type DLQConfig struct {
	LogLevel         slog.Level
	AppRWDatabaseURL Secret
	NATSURL          string
}

// LoadServer parses and validates cmd/server configuration from environment variables.
func LoadServer() (*ServerConfig, error) {
	var errs []error
	cfg := &ServerConfig{
		HTTPAddr:                       envString(&errs, "HTTP_ADDR", defaultHTTPAddr),
		LogLevel:                       envLogLevel(&errs),
		AppRWDatabaseURL:               envRequiredSecret(&errs, "APP_RW_DATABASE_URL"),
		AppRODatabaseURL:               envRequiredSecret(&errs, "APP_RO_DATABASE_URL"),
		NATSURL:                        envRequiredString(&errs, "NATS_URL"),
		AuthJWTPublicKeyPEM:            envRequiredSecret(&errs, "AUTH_JWT_PUBLIC_KEY_PEM"),
		PaymentWebhookSecret:           envRequiredSecret(&errs, "PAYMENT_WEBHOOK_SECRET"),
		EncryptionKEKID:                envRequiredString(&errs, "ENCRYPTION_KEK_ID"),
		APIPoolMaxConns:                envInt32(&errs, "API_POOL_MAX_CONNS", defaultAPIPoolMaxConns),
		IdleInTxTimeout:                envDuration(&errs, "IDLE_IN_TX_TIMEOUT", defaultIdleInTxTimeout),
		ShutdownTimeout:                envDuration(&errs, "SHUTDOWN_TIMEOUT", defaultShutdownTimeout),
		TransferSnapshotEvery:          envInt64(&errs, "TRANSFER_SNAPSHOT_EVERY", 5),
		AccountSnapshotEvery:           envInt64(&errs, "ACCOUNT_SNAPSHOT_EVERY", 10),
		EntrySnapshotEvery:             envInt64(&errs, "ENTRY_SNAPSHOT_EVERY", 5),
		TransferApprovalThresholdMinor: envInt64(&errs, "TRANSFER_APPROVAL_THRESHOLD_MINOR", defaultApprovalThreshold),
	}

	if cfg.TransferApprovalThresholdMinor < 0 {
		errs = append(errs, fmt.Errorf("TRANSFER_APPROVAL_THRESHOLD_MINOR: must be >= 0 (got %d)", cfg.TransferApprovalThresholdMinor))
	}

	if cfg.APIPoolMaxConns < 10 {
		errs = append(errs, fmt.Errorf("API_POOL_MAX_CONNS: must be >= 10 (got %d)", cfg.APIPoolMaxConns))
	}
	if !cfg.AuthJWTPublicKeyPEM.IsEmpty() {
		pub, err := parseEd25519PublicKeyPEM(cfg.AuthJWTPublicKeyPEM.Expose())
		if err != nil {
			errs = append(errs, fmt.Errorf("AUTH_JWT_PUBLIC_KEY_PEM: %w", err))
		} else {
			cfg.AuthJWTPublicKey = pub
		}
	}
	keys, err := loadEncryptionKeys(cfg.EncryptionKEKID)
	if err != nil {
		errs = append(errs, err)
	} else {
		cfg.EncryptionKeys = keys
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

// LoadWorker parses and validates cmd/worker configuration from environment variables.
func LoadWorker() (*WorkerConfig, error) {
	var errs []error
	cfg := &WorkerConfig{
		LogLevel:                 envLogLevel(&errs),
		TransfersWorkerDBURL:     envRequiredSecret(&errs, "TRANSFERS_WORKER_DATABASE_URL"),
		LedgerWorkerDBURL:        envRequiredSecret(&errs, "LEDGER_WORKER_DATABASE_URL"),
		NATSURL:                  envRequiredString(&errs, "NATS_URL"),
		EncryptionKEKID:          envRequiredString(&errs, "ENCRYPTION_KEK_ID"),
		PaymentProviderURL:       envRequiredString(&errs, "PAYMENT_PROVIDER_URL"),
		WorkerPoolMaxConns:       envInt32(&errs, "WORKER_POOL_MAX_CONNS", defaultWorkerPoolMaxConns),
		IdleInTxTimeout:          envDuration(&errs, "IDLE_IN_TX_TIMEOUT", defaultIdleInTxTimeout),
		TransferSnapshotEvery:    envInt64(&errs, "TRANSFER_SNAPSHOT_EVERY", 5),
		AccountSnapshotEvery:     envInt64(&errs, "ACCOUNT_SNAPSHOT_EVERY", 10),
		EntrySnapshotEvery:       envInt64(&errs, "ENTRY_SNAPSHOT_EVERY", 5),
		PaymentProviderTimeout:   envDuration(&errs, "PAYMENT_PROVIDER_TIMEOUT", 5*time.Second),
		ConsumerMaxRetries:       int(envInt64(&errs, "CONSUMER_MAX_RETRIES", 3)),
		WatermillMaxRetries:      int(envInt64(&errs, "WATERMILL_MAX_RETRIES", 3)),
		ConsumerReadinessTimeout: envDuration(&errs, "CONSUMER_READINESS_TIMEOUT", 15*time.Second),
	}

	if cfg.WorkerPoolMaxConns < 8 {
		errs = append(errs, fmt.Errorf("WORKER_POOL_MAX_CONNS: must be >= 8 (got %d)", cfg.WorkerPoolMaxConns))
	}
	keys, err := loadEncryptionKeys(cfg.EncryptionKEKID)
	if err != nil {
		errs = append(errs, err)
	} else {
		cfg.EncryptionKeys = keys
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

// LoadMigrate parses and validates cmd/migrate configuration.
func LoadMigrate() (*MigrateConfig, error) {
	var errs []error
	cfg := &MigrateConfig{
		LogLevel:               envLogLevel(&errs),
		AppMigratorDatabaseURL: envRequiredSecret(&errs, "APP_MIGRATOR_DATABASE_URL"),
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

// LoadDLQ parses and validates cmd/dlq configuration.
func LoadDLQ() (*DLQConfig, error) {
	var errs []error
	cfg := &DLQConfig{
		LogLevel:         envLogLevel(&errs),
		AppRWDatabaseURL: envRequiredSecret(&errs, "APP_RW_DATABASE_URL"),
		NATSURL:          envRequiredString(&errs, "NATS_URL"),
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

func loadEncryptionKeys(activeKEKID string) (map[string][]byte, error) {
	rawB64 := strings.TrimSpace(os.Getenv("ENCRYPTION_KEK_BASE64"))
	if rawB64 == "" {
		return nil, errors.New("ENCRYPTION_KEK_BASE64: required environment variable is not set")
	}
	activeKey, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil || len(activeKey) != requiredKEKBytes {
		return nil, fmt.Errorf("ENCRYPTION_KEK_BASE64: must be base64-encoded %d-byte key", requiredKEKBytes)
	}
	keys := make(map[string][]byte)
	if strings.TrimSpace(activeKEKID) != "" {
		keys[activeKEKID] = activeKey
	}

	prevJSON := strings.TrimSpace(os.Getenv("ENCRYPTION_PREVIOUS_KEKS_JSON"))
	if prevJSON != "" {
		var prevMap map[string]string
		if err := json.Unmarshal([]byte(prevJSON), &prevMap); err != nil {
			return nil, errors.New("ENCRYPTION_PREVIOUS_KEKS_JSON: invalid JSON map")
		}
		for id, b64 := range prevMap {
			k, dErr := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
			if dErr != nil || len(k) != requiredKEKBytes {
				return nil, fmt.Errorf("ENCRYPTION_PREVIOUS_KEKS_JSON[%q]: must be base64-encoded %d-byte key", id, requiredKEKBytes)
			}
			keys[id] = k
		}
	}
	return keys, nil
}

func parseEd25519PublicKeyPEM(pemStr string) (ed25519.PublicKey, error) {
	// Support literal "\n" escapes commonly passed through env files.
	normalized := strings.ReplaceAll(strings.TrimSpace(pemStr), `\n`, "\n")
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	edPub, ok := pub.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("public key must be Ed25519")
	}
	return edPub, nil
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

func envLogLevel(errs *[]error) slog.Level {
	raw := envString(errs, "LOG_LEVEL", defaultLogLevel)
	var level slog.Level
	if err := level.UnmarshalText([]byte(raw)); err != nil {
		*errs = append(*errs, fmt.Errorf("LOG_LEVEL: invalid log level %q", raw))
		return slog.LevelInfo
	}
	return level
}

func envInt64(errs *[]error, key string, def int64) int64 {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	v := strings.TrimSpace(raw)
	if v == "" {
		*errs = append(*errs, fmt.Errorf("%s: must not be empty", key))
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid integer %q", key, v))
		return def
	}
	return n
}

func envInt32(errs *[]error, key string, def int32) int32 {
	n := envInt64(errs, key, int64(def))
	if n < 0 || n > 10000 {
		*errs = append(*errs, fmt.Errorf("%s: out of range %d", key, n))
		return def
	}
	return int32(n)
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
	if err != nil || d <= 0 {
		*errs = append(*errs, fmt.Errorf("%s: invalid positive duration %q", key, v))
		return def
	}
	return d
}
