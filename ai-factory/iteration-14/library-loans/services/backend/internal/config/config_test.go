package config_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/example/library-loans/services/backend/internal/config"
)

func testKey32() string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
}

func TestSecretRedaction(t *testing.T) {
	const raw = "redaction-test-value-not-a-real-secret"
	s := config.NewSecret(raw)

	if got := s.String(); got != "[REDACTED]" {
		t.Fatalf("String() = %q, want [REDACTED]", got)
	}
	if got := fmt.Sprintf("%#v", s); got != "[REDACTED]" {
		t.Fatalf("GoString() = %q, want [REDACTED]", got)
	}
	if got := s.Expose(); got != raw {
		t.Fatalf("Expose() = %q, want %q", got, raw)
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.Info("check", "secret", s)
	if strings.Contains(buf.String(), raw) {
		t.Fatalf("slog output leaked raw secret: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "[REDACTED]") {
		t.Fatalf("slog output missing [REDACTED]: %s", buf.String())
	}
}

func TestLoadAPIConfig_MissingRequiredAggregatesErrors(t *testing.T) {
	t.Setenv("HTTP_ADDR", "  ")
	t.Setenv("READ_TIMEOUT", "not-a-duration")
	t.Setenv("DB_MAX_CONNS", "0")
	t.Setenv("ENCRYPTION_KEK", base64.StdEncoding.EncodeToString([]byte("short")))

	_, err := config.LoadAPIConfig()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	msg := err.Error()
	for _, want := range []string{
		"HTTP_ADDR", "READ_TIMEOUT", "DB_MAX_CONNS",
		"DATABASE_URL", "READ_DATABASE_URL", "NATS_URL",
		"AUTH_SIGNING_KEY", "ENCRYPTION_KEK", "BLIND_INDEX_KEY",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestLoadAPIConfig_Defaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_rw:pass@127.0.0.1:19300/library_loans?sslmode=disable")
	t.Setenv("READ_DATABASE_URL", "postgres://app_ro:pass@127.0.0.1:19300/library_loans?sslmode=disable")
	t.Setenv("NATS_URL", "nats://127.0.0.1:19301")
	t.Setenv("AUTH_SIGNING_KEY", "test-signing-key-at-least-32-bytes!!")
	t.Setenv("ENCRYPTION_KEK", testKey32())
	t.Setenv("BLIND_INDEX_KEY", testKey32())

	cfg, err := config.LoadAPIConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %v, want 15s", cfg.ReadTimeout)
	}
	if cfg.DBMaxConns != 16 {
		t.Errorf("DBMaxConns = %d, want 16", cfg.DBMaxConns)
	}
}

func TestLoadWorkerConfig_Valid(t *testing.T) {
	t.Setenv("NATS_URL", "nats://127.0.0.1:19301")
	t.Setenv("PATRONS_WORKER_DATABASE_URL", "postgres://patrons_worker:pass@127.0.0.1:19300/library_loans?sslmode=disable")
	t.Setenv("CATALOG_WORKER_DATABASE_URL", "postgres://catalog_worker:pass@127.0.0.1:19300/library_loans?sslmode=disable")
	t.Setenv("LOANS_WORKER_DATABASE_URL", "postgres://loans_worker:pass@127.0.0.1:19300/library_loans?sslmode=disable")
	t.Setenv("FINES_WORKER_DATABASE_URL", "postgres://fines_worker:pass@127.0.0.1:19300/library_loans?sslmode=disable")
	t.Setenv("AUDIT_WORKER_DATABASE_URL", "postgres://audit_worker:pass@127.0.0.1:19300/library_loans?sslmode=disable")

	cfg, err := config.LoadWorkerConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.WorkerBatchSize != 64 {
		t.Errorf("WorkerBatchSize = %d, want 64", cfg.WorkerBatchSize)
	}
}

func TestLoadDLQConfig_RequiresDatabaseURL(t *testing.T) {
	if _, err := config.LoadDLQConfig(); err == nil {
		t.Fatal("expected error when DATABASE_URL is unset")
	}
}
