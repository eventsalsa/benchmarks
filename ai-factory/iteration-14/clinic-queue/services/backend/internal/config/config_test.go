package config_test

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/example/clinic-queue/services/backend/internal/config"
)

func TestSecretRedaction(t *testing.T) {
	t.Parallel()

	s := config.NewSecret("super-secret-dsn")
	if got := s.String(); got != "[REDACTED]" {
		t.Fatalf("String() = %q, want [REDACTED]", got)
	}
	if got := s.GoString(); got != "[REDACTED]" {
		t.Fatalf("GoString() = %q, want [REDACTED]", got)
	}
	if got := fmt.Sprintf("%v %#v", s, s); strings.Contains(got, "super-secret-dsn") {
		t.Fatalf("formatted secret leaked plaintext: %q", got)
	}
	if got := s.LogValue().String(); got != "[REDACTED]" {
		t.Fatalf("LogValue() = %q, want [REDACTED]", got)
	}
	if got := slog.Any("dsn", s).Value.LogValuer().LogValue().String(); got != "[REDACTED]" {
		t.Fatalf("slog attribute leaked value: %q", got)
	}
	if got := s.Expose(); got != "super-secret-dsn" {
		t.Fatalf("Expose() = %q, want super-secret-dsn", got)
	}
}

func TestLoadServerDefaultsAndRequired(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("READ_TIMEOUT", "not-a-duration")
	t.Setenv("SHUTDOWN_TIMEOUT", "-1s")
	t.Setenv("KEK_CACHE_TTL", "11s")
	t.Setenv("APP_RW_DATABASE_URL", "")
	t.Setenv("APP_RO_DATABASE_URL", "")
	t.Setenv("RECEPTION_WORKER_DATABASE_URL", "")
	t.Setenv("CONSULTATIONS_WORKER_DATABASE_URL", "")
	t.Setenv("NATS_URL", "")
	t.Setenv("KEK_RING_JSON", "")
	t.Setenv("CURRENT_KEK_ID", "")
	t.Setenv("BLIND_INDEX_KEY", "")
	t.Setenv("KIOSK_CREDENTIAL_HASH_KEY", "")
	t.Setenv("JWT_SIGNING_KEY", "")

	_, err := config.LoadServer()
	if err == nil {
		t.Fatal("expected aggregated error, got nil")
	}
	for _, want := range []string{
		"HTTP_ADDR",
		"READ_TIMEOUT",
		"SHUTDOWN_TIMEOUT",
		"KEK_CACHE_TTL",
		"APP_RW_DATABASE_URL",
		"APP_RO_DATABASE_URL",
		"RECEPTION_WORKER_DATABASE_URL",
		"CONSULTATIONS_WORKER_DATABASE_URL",
		"NATS_URL",
		"KEK_RING_JSON",
		"CURRENT_KEK_ID",
		"BLIND_INDEX_KEY",
		"KIOSK_CREDENTIAL_HASH_KEY",
		"JWT_SIGNING_KEY",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing key %q", err.Error(), want)
		}
	}
}

func TestLoadServerSuccess(t *testing.T) {
	key32 := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	t.Setenv("APP_RW_DATABASE_URL", "postgres://app_rw:pw@127.0.0.1:19100/clinic_queue")
	t.Setenv("APP_RO_DATABASE_URL", "postgres://app_ro:pw@127.0.0.1:19100/clinic_queue")
	t.Setenv("RECEPTION_WORKER_DATABASE_URL", "postgres://reception_worker:pw@127.0.0.1:19100/clinic_queue")
	t.Setenv("CONSULTATIONS_WORKER_DATABASE_URL", "postgres://consultations_worker:pw@127.0.0.1:19100/clinic_queue")
	t.Setenv("NATS_URL", "nats://127.0.0.1:19101")
	t.Setenv("KEK_RING_JSON", fmt.Sprintf(`{"kek-v1":"%s"}`, key32))
	t.Setenv("CURRENT_KEK_ID", "kek-v1")
	t.Setenv("BLIND_INDEX_KEY", key32)
	t.Setenv("KIOSK_CREDENTIAL_HASH_KEY", base64.StdEncoding.EncodeToString([]byte("abcdefghijklmnopqrstuvwxyz012345")))
	t.Setenv("JWT_SIGNING_KEY", "jwt-signing-secret-must-be-at-least-32-bytes")

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("LoadServer() unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.ReadTimeout != 15*time.Second {
		t.Fatalf("ReadTimeout = %s, want 15s", cfg.ReadTimeout)
	}
	if cfg.KEKCacheTTL != 10*time.Second {
		t.Fatalf("KEKCacheTTL = %s, want 10s", cfg.KEKCacheTTL)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() unexpected error: %v", err)
	}
}

func TestLoadDLQMissingAndSuccess(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("NATS_URL", "")
	if _, err := config.LoadDLQ(); err == nil {
		t.Fatal("expected error for empty DATABASE_URL/NATS_URL, got nil")
	}

	t.Setenv("DATABASE_URL", "postgres://app_rw:pw@127.0.0.1:19100/clinic_queue")
	t.Setenv("NATS_URL", "nats://127.0.0.1:19101")
	cfg, err := config.LoadDLQ()
	if err != nil {
		t.Fatalf("LoadDLQ() unexpected error: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() unexpected error: %v", err)
	}
}
