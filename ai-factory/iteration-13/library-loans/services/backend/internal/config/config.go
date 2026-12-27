// Package config loads and validates typed runtime configuration from environment variables.
package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const redacted = "[REDACTED]"

// Secret wraps sensitive configuration values so they never leak into logs or formatted output.
type Secret string

// String redacts the secret value.
func (Secret) String() string { return redacted }

// GoString redacts the secret value.
func (Secret) GoString() string { return redacted }

// LogValue redacts the secret value in slog output.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// Expose returns the underlying secret value. Call only at trusted wiring boundaries.
func (s Secret) Expose() string { return string(s) }

// IsEmpty reports whether the underlying secret is blank.
func (s Secret) IsEmpty() bool { return strings.TrimSpace(string(s)) == "" }

// Config holds validated runtime configuration for api, worker, dlq, and migrate entrypoints.
type Config struct {
	AppEnv         string
	HTTPAddr       string
	ShutdownPeriod time.Duration

	DatabaseRWURL       Secret
	DatabaseROURL       Secret
	DatabaseMigratorURL Secret

	PatronsWorkerURL Secret
	CatalogWorkerURL Secret
	LendingWorkerURL Secret
	BillingWorkerURL Secret
	AuditWorkerURL   Secret

	PoolMaxConns   int32
	PoolMinConns   int32
	IdleTxTimeout  time.Duration
	KEKCacheTTL    time.Duration
	NATSURL        string
	NATSStreamName string
	DLQMaxRetries  int

	AuthJWTSecret   Secret
	AuthJWTIssuer   string
	AuthJWTAudience string

	KEKCurrentID     string
	KEKRing          map[string][]byte
	BlindIndexSecret Secret
}

// LoadAPI validates configuration required by cmd/api.
func LoadAPI() (Config, error) {
	return load(true, false, false, false)
}

// LoadWorker validates configuration required by cmd/worker.
func LoadWorker() (Config, error) {
	return load(false, true, false, false)
}

// LoadDLQ validates configuration required by cmd/dlq.
func LoadDLQ() (Config, error) {
	return load(false, false, true, false)
}

// LoadMigrate validates configuration required by cmd/migrate.
func LoadMigrate() (Config, error) {
	return load(false, false, false, true)
}

func load(needAPI, needWorker, needDLQ, needMigrate bool) (Config, error) {
	var errs []error
	cfg := Config{
		AppEnv:          envOrDefault("APP_ENV", "local"),
		HTTPAddr:        envOrDefault("HTTP_ADDR", ":8080"),
		ShutdownPeriod:  10 * time.Second,
		PoolMaxConns:    16,
		PoolMinConns:    2,
		IdleTxTimeout:   30 * time.Second,
		KEKCacheTTL:     30 * time.Second,
		NATSStreamName:  envOrDefault("NATS_STREAM_NAME", "LIBRARY_LOANS"),
		DLQMaxRetries:   3,
		AuthJWTIssuer:   envOrDefault("AUTH_JWT_ISSUER", "library-loans"),
		AuthJWTAudience: envOrDefault("AUTH_JWT_AUDIENCE", "library-loans-api"),
	}

	if v := strings.TrimSpace(os.Getenv("POOL_MAX_CONNS")); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("POOL_MAX_CONNS must be a positive integer"))
		} else {
			cfg.PoolMaxConns = int32(n)
		}
	}
	if v := strings.TrimSpace(os.Getenv("POOL_MIN_CONNS")); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("POOL_MIN_CONNS must be a non-negative integer"))
		} else {
			cfg.PoolMinConns = int32(n)
		}
	}
	if v := strings.TrimSpace(os.Getenv("KEK_CACHE_TTL")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("KEK_CACHE_TTL must be a positive duration"))
		} else {
			cfg.KEKCacheTTL = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("DLQ_MAX_RETRIES")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			errs = append(errs, fmt.Errorf("DLQ_MAX_RETRIES must be a non-negative integer"))
		} else {
			cfg.DLQMaxRetries = n
		}
	}

	requireSecret := func(key string) Secret {
		val := strings.TrimSpace(os.Getenv(key))
		if val == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
			return ""
		}
		return Secret(val)
	}
	requireString := func(key string) string {
		val := strings.TrimSpace(os.Getenv(key))
		if val == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return val
	}

	if needAPI {
		cfg.DatabaseRWURL = requireSecret("DATABASE_RW_URL")
		cfg.DatabaseROURL = requireSecret("DATABASE_RO_URL")
		cfg.NATSURL = requireString("NATS_URL")
		cfg.AuthJWTSecret = requireSecret("AUTH_JWT_SECRET")
		if len(cfg.AuthJWTSecret.Expose()) > 0 && len(cfg.AuthJWTSecret.Expose()) < 16 {
			errs = append(errs, errors.New("AUTH_JWT_SECRET must be at least 16 bytes"))
		}
		cfg.KEKCurrentID = requireString("KEK_CURRENT_ID")
		ringRaw := requireSecret("KEK_RING_JSON")
		if !ringRaw.IsEmpty() {
			ring, err := parseKEKRing(ringRaw.Expose(), cfg.KEKCurrentID)
			if err != nil {
				errs = append(errs, err)
			} else {
				cfg.KEKRing = ring
			}
		}
		cfg.BlindIndexSecret = requireSecret("BLIND_INDEX_SECRET")
		if !cfg.BlindIndexSecret.IsEmpty() && len(cfg.BlindIndexSecret.Expose()) < 16 {
			errs = append(errs, errors.New("BLIND_INDEX_SECRET must be at least 16 bytes"))
		}
	}

	if needWorker {
		cfg.NATSURL = requireString("NATS_URL")
		cfg.PatronsWorkerURL = requireSecret("PATRONS_WORKER_DATABASE_URL")
		cfg.CatalogWorkerURL = requireSecret("CATALOG_WORKER_DATABASE_URL")
		cfg.LendingWorkerURL = requireSecret("LENDING_WORKER_DATABASE_URL")
		cfg.BillingWorkerURL = requireSecret("BILLING_WORKER_DATABASE_URL")
		cfg.AuditWorkerURL = requireSecret("AUDIT_WORKER_DATABASE_URL")
	}

	if needDLQ {
		cfg.DatabaseRWURL = requireSecret("DATABASE_RW_URL")
		if v := strings.TrimSpace(os.Getenv("NATS_URL")); v != "" {
			cfg.NATSURL = v
		}
	}

	if needMigrate {
		cfg.DatabaseMigratorURL = requireSecret("DATABASE_MIGRATOR_URL")
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

func parseKEKRing(raw, currentID string) (map[string][]byte, error) {
	var encoded map[string]string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil {
		return nil, errors.New("KEK_RING_JSON must be valid JSON object mapping key ID to base64 32-byte key")
	}
	if len(encoded) == 0 {
		return nil, errors.New("KEK_RING_JSON must contain at least one key")
	}
	out := make(map[string][]byte, len(encoded))
	for id, b64 := range encoded {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("KEK_RING_JSON contains empty key ID")
		}
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil || len(key) != 32 {
			return nil, fmt.Errorf("KEK_RING_JSON entry %q must be base64-encoded 32 bytes", id)
		}
		out[id] = key
	}
	if currentID != "" {
		if _, ok := out[currentID]; !ok {
			return nil, fmt.Errorf("KEK_CURRENT_ID %q not found in KEK_RING_JSON", currentID)
		}
	}
	return out, nil
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
