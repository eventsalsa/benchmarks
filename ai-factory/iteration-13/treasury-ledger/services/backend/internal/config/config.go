// Package config loads and validates typed runtime application configuration
// from environment variables with fail-fast startup errors and redacted secrets.
package config

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr              = ":8080"
	defaultShutdownTimeout       = 10 * time.Second
	defaultTransferSnapshot      = 10
	defaultAccountSnapshot       = 20
	defaultJournalSnapshot       = 10
	defaultTransferApprovalMinor = int64(1_000_000)
	defaultHTTPClientTimeout     = 5 * time.Second
	defaultWebhookSkewWindow     = 5 * time.Minute
	minKeyBytes                  = 32
	minWebhookSecretLen          = 16
	minJWTHS256SecretLen         = 16
)

// KEKConfig holds local/env-injected KEK configuration for Release 1.
// Historical KEKs remain mounted in Keys alongside ActiveKeyID during rotation.
type KEKConfig struct {
	ActiveKeyID string
	Keys        map[string][]byte
}

// String redacts KEK material.
func (KEKConfig) String() string { return "[REDACTED]" }

// GoString redacts KEK material.
func (KEKConfig) GoString() string { return "[REDACTED]" }

// AuthConfig holds JWT verification settings (RS256 and/or HS256).
type AuthConfig struct {
	HS256Secret SecretString
	RS256PubKey *rsa.PublicKey
	ExpectedIss string
	ExpectedAud string
}

// ServerConfig holds runtime settings for cmd/server.
type ServerConfig struct {
	HTTPAddr                       string
	ShutdownTimeout                time.Duration
	WriteDatabaseURL               SecretString
	ReadDatabaseURL                SecretString
	NATSURL                        string
	KEK                            KEKConfig
	BlindIndexSecret               SecretString
	BlindIndexKey                  []byte
	Auth                           AuthConfig
	WebhookSigningSecret           SecretString
	WebhookSkewWindow              time.Duration
	TransferApprovalThresholdMinor int64
	TransferSnapshot               int
	AccountSnapshot                int
	JournalSnapshot                int
}

// WorkerConfig holds runtime settings for cmd/worker.
type WorkerConfig struct {
	ShutdownTimeout        time.Duration
	TransfersWorkerDBURL   SecretString
	LedgerWorkerDBURL      SecretString
	NATSURL                string
	KEK                    KEKConfig
	BlindIndexSecret       SecretString
	BlindIndexKey          []byte
	PaymentProviderURL     string
	NotificationServiceURL string
	HTTPClientTimeout      time.Duration
	TransferSnapshot       int
	AccountSnapshot        int
	JournalSnapshot        int
}

// DLQConfig holds runtime settings for cmd/dlq.
type DLQConfig struct {
	DatabaseURL SecretString
	NATSURL     string
}

// SecretString wraps sensitive values so formatting redacts the underlying text.
type SecretString struct {
	value string
}

// NewSecretString constructs a SecretString.
func NewSecretString(value string) SecretString {
	return SecretString{value: value}
}

// Value returns the raw secret value. Avoid logging or serializing it directly.
func (s SecretString) Value() string { return s.value }

// String returns a redacted placeholder.
func (SecretString) String() string { return "[REDACTED]" }

// GoString returns a redacted placeholder.
func (SecretString) GoString() string { return "[REDACTED]" }

// MarshalText returns a redacted placeholder.
func (SecretString) MarshalText() ([]byte, error) { return []byte("[REDACTED]"), nil }

// LoadServerConfig reads and validates configuration for cmd/server.
func LoadServerConfig(getenv func(string) string) (ServerConfig, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var errs []error

	httpAddr := envOrDefault(getenv, "HTTP_ADDR", defaultHTTPAddr)
	shutdownTimeout, err := parseDuration(getenv, "SHUTDOWN_TIMEOUT", defaultShutdownTimeout)
	if err != nil {
		errs = append(errs, err)
	}
	writeDBURL, err := requireURL(getenv, "DATABASE_URL", "postgres", "postgresql")
	if err != nil {
		errs = append(errs, err)
	}
	readDBURL, err := requireURL(getenv, "READ_DATABASE_URL", "postgres", "postgresql")
	if err != nil {
		errs = append(errs, err)
	}
	natsURL, err := requireURL(getenv, "NATS_URL", "nats", "tls")
	if err != nil {
		errs = append(errs, err)
	}
	kekCfg, err := loadKEKConfig(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	bidxSecret, bidxKey, err := loadBlindIndexSecret(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	if err = validateDistinctSecrets(kekCfg, bidxKey); err != nil {
		errs = append(errs, err)
	}
	authCfg, err := loadAuthConfig(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	webhookSecret := strings.TrimSpace(getenv("WEBHOOK_SIGNING_SECRET"))
	if len(webhookSecret) < minWebhookSecretLen {
		errs = append(errs, fmt.Errorf("WEBHOOK_SIGNING_SECRET must be at least %d characters", minWebhookSecretLen))
	}
	txSnap, err := parsePositiveInt(getenv, "TRANSFER_SNAPSHOT_EVERY", defaultTransferSnapshot)
	if err != nil {
		errs = append(errs, err)
	}
	approvalThreshold, err := parseNonNegativeInt64(getenv, "TRANSFER_APPROVAL_THRESHOLD_MINOR", defaultTransferApprovalMinor)
	if err != nil {
		errs = append(errs, err)
	}
	accSnap, err := parsePositiveInt(getenv, "ACCOUNT_SNAPSHOT_EVERY", defaultAccountSnapshot)
	if err != nil {
		errs = append(errs, err)
	}
	jeSnap, err := parsePositiveInt(getenv, "JOURNAL_ENTRY_SNAPSHOT_EVERY", defaultJournalSnapshot)
	if err != nil {
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{
		HTTPAddr:                       httpAddr,
		ShutdownTimeout:                shutdownTimeout,
		WriteDatabaseURL:               NewSecretString(writeDBURL),
		ReadDatabaseURL:                NewSecretString(readDBURL),
		NATSURL:                        natsURL,
		KEK:                            kekCfg,
		BlindIndexSecret:               bidxSecret,
		BlindIndexKey:                  bidxKey,
		Auth:                           authCfg,
		WebhookSigningSecret:           NewSecretString(webhookSecret),
		WebhookSkewWindow:              defaultWebhookSkewWindow,
		TransferApprovalThresholdMinor: approvalThreshold,
		TransferSnapshot:               txSnap,
		AccountSnapshot:                accSnap,
		JournalSnapshot:                jeSnap,
	}, nil
}

// LoadWorkerConfig reads and validates configuration for cmd/worker.
func LoadWorkerConfig(getenv func(string) string) (WorkerConfig, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var errs []error

	shutdownTimeout, err := parseDuration(getenv, "SHUTDOWN_TIMEOUT", defaultShutdownTimeout)
	if err != nil {
		errs = append(errs, err)
	}
	transfersDBURL, err := requireURL(getenv, "TRANSFERS_WORKER_DATABASE_URL", "postgres", "postgresql")
	if err != nil {
		errs = append(errs, err)
	}
	ledgerDBURL, err := requireURL(getenv, "LEDGER_WORKER_DATABASE_URL", "postgres", "postgresql")
	if err != nil {
		errs = append(errs, err)
	}
	natsURL, err := requireURL(getenv, "NATS_URL", "nats", "tls")
	if err != nil {
		errs = append(errs, err)
	}
	kekCfg, err := loadKEKConfig(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	bidxSecret, bidxKey, err := loadBlindIndexSecret(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	if err = validateDistinctSecrets(kekCfg, bidxKey); err != nil {
		errs = append(errs, err)
	}
	providerURL, err := requireURL(getenv, "PAYMENT_PROVIDER_URL", "http", "https")
	if err != nil {
		errs = append(errs, err)
	}
	notifierURL, err := requireURL(getenv, "NOTIFICATION_SERVICE_URL", "http", "https")
	if err != nil {
		errs = append(errs, err)
	}
	httpTimeout, err := parseDuration(getenv, "HTTP_CLIENT_TIMEOUT", defaultHTTPClientTimeout)
	if err != nil {
		errs = append(errs, err)
	}
	txSnap, err := parsePositiveInt(getenv, "TRANSFER_SNAPSHOT_EVERY", defaultTransferSnapshot)
	if err != nil {
		errs = append(errs, err)
	}
	accSnap, err := parsePositiveInt(getenv, "ACCOUNT_SNAPSHOT_EVERY", defaultAccountSnapshot)
	if err != nil {
		errs = append(errs, err)
	}
	jeSnap, err := parsePositiveInt(getenv, "JOURNAL_ENTRY_SNAPSHOT_EVERY", defaultJournalSnapshot)
	if err != nil {
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		return WorkerConfig{}, err
	}
	return WorkerConfig{
		ShutdownTimeout:        shutdownTimeout,
		TransfersWorkerDBURL:   NewSecretString(transfersDBURL),
		LedgerWorkerDBURL:      NewSecretString(ledgerDBURL),
		NATSURL:                natsURL,
		KEK:                    kekCfg,
		BlindIndexSecret:       bidxSecret,
		BlindIndexKey:          bidxKey,
		PaymentProviderURL:     providerURL,
		NotificationServiceURL: notifierURL,
		HTTPClientTimeout:      httpTimeout,
		TransferSnapshot:       txSnap,
		AccountSnapshot:        accSnap,
		JournalSnapshot:        jeSnap,
	}, nil
}

// LoadDLQConfig reads and validates configuration for cmd/dlq.
func LoadDLQConfig(getenv func(string) string) (DLQConfig, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var errs []error
	dbURL, err := requireURL(getenv, "DATABASE_URL", "postgres", "postgresql")
	if err != nil {
		errs = append(errs, err)
	}
	natsURL := strings.TrimSpace(getenv("NATS_URL"))
	if natsURL != "" {
		if _, err := requireURL(getenv, "NATS_URL", "nats", "tls"); err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return DLQConfig{}, err
	}
	return DLQConfig{
		DatabaseURL: NewSecretString(dbURL),
		NATSURL:     natsURL,
	}, nil
}

func loadKEKConfig(getenv func(string) string) (KEKConfig, error) {
	activeID := strings.TrimSpace(getenv("KEK_KEY_ID"))
	if activeID == "" {
		return KEKConfig{}, errors.New("KEK_KEY_ID is required")
	}
	activeHex := strings.TrimSpace(getenv("KEK_KEY_HEX"))
	if activeHex == "" {
		return KEKConfig{}, errors.New("KEK_KEY_HEX is required")
	}
	activeKey, err := hex.DecodeString(activeHex)
	if err != nil || len(activeKey) != minKeyBytes {
		return KEKConfig{}, fmt.Errorf("KEK_KEY_HEX must be a valid %d-byte hex-encoded AES-256 key", minKeyBytes)
	}
	keys := map[string][]byte{activeID: activeKey}

	if prevJSON := strings.TrimSpace(getenv("KEK_PREVIOUS_KEYS_JSON")); prevJSON != "" {
		var prev map[string]string
		if err := json.Unmarshal([]byte(prevJSON), &prev); err != nil {
			return KEKConfig{}, errors.New("KEK_PREVIOUS_KEYS_JSON must be a JSON object mapping key_id to hex key")
		}
		for id, h := range prev {
			if strings.TrimSpace(id) == "" {
				return KEKConfig{}, errors.New("KEK_PREVIOUS_KEYS_JSON contains an empty key_id")
			}
			raw, err := hex.DecodeString(strings.TrimSpace(h))
			if err != nil || len(raw) != minKeyBytes {
				return KEKConfig{}, fmt.Errorf("KEK_PREVIOUS_KEYS_JSON[%q] must be a valid %d-byte hex key", id, minKeyBytes)
			}
			keys[id] = raw
		}
	}
	return KEKConfig{ActiveKeyID: activeID, Keys: keys}, nil
}

func loadBlindIndexSecret(getenv func(string) string) (SecretString, []byte, error) {
	rawHex := strings.TrimSpace(getenv("BLIND_INDEX_SECRET_HEX"))
	if rawHex == "" {
		return SecretString{}, nil, errors.New("BLIND_INDEX_SECRET_HEX is required")
	}
	raw, err := hex.DecodeString(rawHex)
	if err != nil || len(raw) < minKeyBytes {
		return SecretString{}, nil, fmt.Errorf("BLIND_INDEX_SECRET_HEX must be at least %d bytes hex-encoded", minKeyBytes)
	}
	return NewSecretString(rawHex), raw, nil
}

func validateDistinctSecrets(kekCfg KEKConfig, bidxKey []byte) error {
	if len(bidxKey) == 0 {
		return nil
	}
	for id, k := range kekCfg.Keys {
		if bytes.Equal(k, bidxKey) {
			return fmt.Errorf("BLIND_INDEX_SECRET_HEX must be distinct from KEK key %q", id)
		}
	}
	return nil
}

func loadAuthConfig(getenv func(string) string) (AuthConfig, error) {
	hs256 := strings.TrimSpace(getenv("JWT_SECRET"))
	rs256PEM := strings.TrimSpace(getenv("JWT_PUBLIC_KEY_PEM"))
	if hs256 == "" && rs256PEM == "" {
		return AuthConfig{}, errors.New("at least one of JWT_SECRET or JWT_PUBLIC_KEY_PEM is required")
	}
	cfg := AuthConfig{
		ExpectedIss: strings.TrimSpace(getenv("JWT_ISSUER")),
		ExpectedAud: strings.TrimSpace(getenv("JWT_AUDIENCE")),
	}
	if hs256 != "" {
		if len(hs256) < minJWTHS256SecretLen {
			return AuthConfig{}, fmt.Errorf("JWT_SECRET must be at least %d characters", minJWTHS256SecretLen)
		}
		cfg.HS256Secret = NewSecretString(hs256)
	}
	if rs256PEM != "" {
		normalized := strings.ReplaceAll(rs256PEM, `\n`, "\n")
		block, _ := pem.Decode([]byte(normalized))
		if block == nil {
			return AuthConfig{}, errors.New("JWT_PUBLIC_KEY_PEM must be a valid PEM block")
		}
		pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return AuthConfig{}, errors.New("JWT_PUBLIC_KEY_PEM is not a valid PKIX public key")
		}
		rsaPub, ok := pubAny.(*rsa.PublicKey)
		if !ok {
			return AuthConfig{}, errors.New("JWT_PUBLIC_KEY_PEM must be an RSA public key")
		}
		cfg.RS256PubKey = rsaPub
	}
	return cfg, nil
}

func envOrDefault(getenv func(string) string, key, fallback string) string {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func requireURL(getenv func(string) string, key string, allowedSchemes ...string) (string, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s is not a valid URL", key)
	}
	for _, s := range allowedSchemes {
		if strings.EqualFold(parsed.Scheme, s) && parsed.Host != "" {
			return raw, nil
		}
	}
	return "", fmt.Errorf("%s must use scheme %s with a non-empty host", key, strings.Join(allowedSchemes, "|"))
}

func parseDuration(getenv func(string) string, key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return fallback, nil
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return 0, fmt.Errorf("%s must be > 0", key)
		}
		return time.Duration(secs) * time.Second, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return d, nil
}

func parsePositiveInt(getenv func(string) string, key string, fallback int) (int, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be > 0", key)
	}
	return n, nil
}

func parseNonNegativeInt64(getenv func(string) string, key string, fallback int64) (int64, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return n, nil
}
