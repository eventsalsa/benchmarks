package config_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/example/treasury-ledger/services/backend/internal/config"
)

func TestSecretRedaction(t *testing.T) {
	s := config.NewSecret("super-secret-value")
	if got := s.String(); got != "[REDACTED]" {
		t.Fatalf("String() = %q, want [REDACTED]", got)
	}
	if got := fmt.Sprintf("%#v", s); got != "[REDACTED]" {
		t.Fatalf("GoString() = %q, want [REDACTED]", got)
	}
	if got := s.LogValue(); got.Kind() != slog.KindString || got.String() != "[REDACTED]" {
		t.Fatalf("LogValue() = %v, want [REDACTED]", got)
	}
	if s.Expose() != "super-secret-value" {
		t.Fatalf("Expose() mismatch")
	}
}

func TestLoadServerAggregatesErrors(t *testing.T) {
	t.Setenv("APP_RW_DATABASE_URL", "")
	t.Setenv("APP_RO_DATABASE_URL", "")
	t.Setenv("NATS_URL", "")
	t.Setenv("AUTH_JWT_PUBLIC_KEY_PEM", "")
	t.Setenv("PAYMENT_WEBHOOK_SECRET", "")
	t.Setenv("ENCRYPTION_KEK_ID", "")
	t.Setenv("ENCRYPTION_KEK_BASE64", "not-valid-key")

	_, err := config.LoadServer()
	if err == nil {
		t.Fatal("expected error for missing server env vars")
	}
	msg := err.Error()
	for _, key := range []string{
		"APP_RW_DATABASE_URL",
		"APP_RO_DATABASE_URL",
		"NATS_URL",
		"AUTH_JWT_PUBLIC_KEY_PEM",
		"PAYMENT_WEBHOOK_SECRET",
		"ENCRYPTION_KEK_ID",
		"ENCRYPTION_KEK_BASE64",
	} {
		if !strings.Contains(msg, key) {
			t.Fatalf("expected error to mention %s, got: %s", key, msg)
		}
	}
}

func TestLoadServerValid(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal pubkey: %v", err)
	}
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	kek := make([]byte, 32)
	_, _ = rand.Read(kek)

	t.Setenv("HTTP_ADDR", ":18080")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("APP_RW_DATABASE_URL", "postgres://app_rw:pw@localhost/db")
	t.Setenv("APP_RO_DATABASE_URL", "postgres://app_ro:pw@localhost/db")
	t.Setenv("NATS_URL", "nats://localhost:4222")
	t.Setenv("AUTH_JWT_PUBLIC_KEY_PEM", pemStr)
	t.Setenv("PAYMENT_WEBHOOK_SECRET", "wh-secret")
	t.Setenv("ENCRYPTION_KEK_ID", "kek-v1")
	t.Setenv("ENCRYPTION_KEK_BASE64", base64.StdEncoding.EncodeToString(kek))

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("LoadServer failed: %v", err)
	}
	if cfg.HTTPAddr != ":18080" || len(cfg.EncryptionKeys) != 1 || len(cfg.AuthJWTPublicKey) != ed25519.PublicKeySize {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.TransferApprovalThresholdMinor != 1_000_000 {
		t.Fatalf("expected default threshold 1000000, got %d", cfg.TransferApprovalThresholdMinor)
	}

	// Explicit 0 threshold allowed.
	t.Setenv("TRANSFER_APPROVAL_THRESHOLD_MINOR", "0")
	cfgZero, err := config.LoadServer()
	if err != nil || cfgZero.TransferApprovalThresholdMinor != 0 {
		t.Fatalf("expected 0 threshold allowed, got %v err=%v", cfgZero, err)
	}

	// Negative threshold fails fast.
	t.Setenv("TRANSFER_APPROVAL_THRESHOLD_MINOR", "-1")
	if _, err := config.LoadServer(); err == nil || !strings.Contains(err.Error(), "TRANSFER_APPROVAL_THRESHOLD_MINOR") {
		t.Fatalf("expected fail-fast error for negative threshold, got %v", err)
	}

	// Non-integer threshold fails fast.
	t.Setenv("TRANSFER_APPROVAL_THRESHOLD_MINOR", "abc")
	if _, err := config.LoadServer(); err == nil || !strings.Contains(err.Error(), "TRANSFER_APPROVAL_THRESHOLD_MINOR") {
		t.Fatalf("expected fail-fast error for non-integer threshold, got %v", err)
	}
}
