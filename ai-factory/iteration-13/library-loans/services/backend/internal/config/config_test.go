package config_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/example/library-loans/services/backend/internal/config"
)

func TestSecretRedaction(t *testing.T) {
	s := config.Secret("super-sensitive-value")
	if got := s.String(); got != "[REDACTED]" {
		t.Fatalf("String() leaked secret: %q", got)
	}
	if got := fmt.Sprintf("%#v", s); !strings.Contains(got, "[REDACTED]") || strings.Contains(got, "super-sensitive-value") {
		t.Fatalf("GoString() leaked secret: %q", got)
	}
	if got := s.LogValue().String(); got != "[REDACTED]" {
		t.Fatalf("LogValue() leaked secret: %q", got)
	}
	if s.Expose() != "super-sensitive-value" {
		t.Fatalf("Expose() mismatch")
	}
}

func TestLoadAPIFailsFastOnMissingEnv(t *testing.T) {
	for _, k := range []string{
		"DATABASE_RW_URL", "DATABASE_RO_URL", "NATS_URL",
		"AUTH_JWT_SECRET", "KEK_CURRENT_ID", "KEK_RING_JSON", "BLIND_INDEX_SECRET",
	} {
		t.Setenv(k, "")
	}
	_, err := config.LoadAPI()
	if err == nil {
		t.Fatal("expected error when required env vars are missing")
	}
	msg := err.Error()
	for _, want := range []string{"DATABASE_RW_URL", "DATABASE_RO_URL", "NATS_URL", "AUTH_JWT_SECRET", "KEK_CURRENT_ID", "KEK_RING_JSON", "BLIND_INDEX_SECRET"} {
		if !strings.Contains(msg, want) {
			t.Errorf("expected aggregated error to mention %s, got: %s", want, msg)
		}
	}
}
