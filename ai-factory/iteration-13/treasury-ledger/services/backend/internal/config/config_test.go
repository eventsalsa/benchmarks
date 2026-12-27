package config_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/example/treasury-ledger/services/backend/internal/config"
)

const (
	testKEKHex  = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	testBidxHex = "1f1e1d1c1b1a191817161514131211100f0e0d0c0b0a09080706050403020100"
)

func TestLoadServerConfig(t *testing.T) {
	env := map[string]string{
		"HTTP_ADDR":              ":9090",
		"SHUTDOWN_TIMEOUT":       "15s",
		"DATABASE_URL":           "postgres://app_rw:secret@postgres:5432/treasury?sslmode=disable",
		"READ_DATABASE_URL":      "postgres://app_ro:secret@postgres:5432/treasury?sslmode=disable",
		"NATS_URL":               "nats://nats:4222",
		"KEK_KEY_ID":             "kek-1",
		"KEK_KEY_HEX":            testKEKHex,
		"BLIND_INDEX_SECRET_HEX": testBidxHex,
		"JWT_SECRET":             "super-secret-hs256-jwt-key-1234",
		"WEBHOOK_SIGNING_SECRET": "super-secret-webhook-key-1234",
	}

	cfg, err := config.LoadServerConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":9090" {
		t.Fatalf("got HTTPAddr %q, want :9090", cfg.HTTPAddr)
	}
	if cfg.ShutdownTimeout != 15*time.Second {
		t.Fatalf("got ShutdownTimeout %v, want 15s", cfg.ShutdownTimeout)
	}
	if rendered := fmt.Sprintf("%v", cfg.WriteDatabaseURL); rendered != "[REDACTED]" {
		t.Fatalf("secret leaked: %q", rendered)
	}
	if rendered := fmt.Sprintf("%v", cfg.KEK); rendered != "[REDACTED]" {
		t.Fatalf("KEK leaked: %q", rendered)
	}
	if rendered := fmt.Sprintf("%v", cfg.WebhookSigningSecret); rendered != "[REDACTED]" {
		t.Fatalf("webhook secret leaked: %q", rendered)
	}
	if cfg.TransferApprovalThresholdMinor != 1_000_000 {
		t.Fatalf("got default TransferApprovalThresholdMinor %d, want 1000000", cfg.TransferApprovalThresholdMinor)
	}

	env["TRANSFER_APPROVAL_THRESHOLD_MINOR"] = "0"
	cfgZero, err := config.LoadServerConfig(func(k string) string { return env[k] })
	if err != nil || cfgZero.TransferApprovalThresholdMinor != 0 {
		t.Fatalf("expected 0 threshold to succeed, got %d (err=%v)", cfgZero.TransferApprovalThresholdMinor, err)
	}
	env["TRANSFER_APPROVAL_THRESHOLD_MINOR"] = "-1"
	if _, err := config.LoadServerConfig(func(k string) string { return env[k] }); err == nil || !strings.Contains(err.Error(), "TRANSFER_APPROVAL_THRESHOLD_MINOR") {
		t.Fatalf("expected negative threshold error, got %v", err)
	}
	env["TRANSFER_APPROVAL_THRESHOLD_MINOR"] = "abc"
	if _, err := config.LoadServerConfig(func(k string) string { return env[k] }); err == nil || !strings.Contains(err.Error(), "TRANSFER_APPROVAL_THRESHOLD_MINOR") {
		t.Fatalf("expected invalid threshold error, got %v", err)
	}
}

func TestLoadServerConfigMissingRequired(t *testing.T) {
	_, err := config.LoadServerConfig(func(string) string { return "" })
	if err == nil {
		t.Fatal("expected error for missing required config")
	}
	msg := err.Error()
	for _, want := range []string{
		"DATABASE_URL is required",
		"READ_DATABASE_URL is required",
		"NATS_URL is required",
		"KEK_KEY_ID is required",
		"BLIND_INDEX_SECRET_HEX is required",
		"JWT_SECRET or JWT_PUBLIC_KEY_PEM",
		"WEBHOOK_SIGNING_SECRET",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q missing %q", msg, want)
		}
	}
}

func TestLoadWorkerConfig(t *testing.T) {
	env := map[string]string{
		"TRANSFERS_WORKER_DATABASE_URL": "postgres://transfers_worker:secret@postgres:5432/treasury?sslmode=disable",
		"LEDGER_WORKER_DATABASE_URL":    "postgres://ledger_worker:secret@postgres:5432/treasury?sslmode=disable",
		"NATS_URL":                      "nats://nats:4222",
		"KEK_KEY_ID":                    "kek-1",
		"KEK_KEY_HEX":                   testKEKHex,
		"BLIND_INDEX_SECRET_HEX":        testBidxHex,
		"PAYMENT_PROVIDER_URL":          "http://mock-provider:8090",
		"NOTIFICATION_SERVICE_URL":      "http://mock-notifier:8091",
	}

	cfg, err := config.LoadWorkerConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("got default ShutdownTimeout %v, want 10s", cfg.ShutdownTimeout)
	}
	if cfg.TransferSnapshot != 10 || cfg.AccountSnapshot != 20 || cfg.JournalSnapshot != 10 {
		t.Fatalf("unexpected snapshot defaults: %d/%d/%d", cfg.TransferSnapshot, cfg.AccountSnapshot, cfg.JournalSnapshot)
	}
}

func TestLoadDLQConfig(t *testing.T) {
	env := map[string]string{
		"DATABASE_URL": "postgres://app_rw:secret@postgres:5432/treasury?sslmode=disable",
		"NATS_URL":     "nats://nats:4222",
	}
	if _, err := config.LoadDLQConfig(func(k string) string { return env[k] }); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := config.LoadDLQConfig(func(string) string { return "http://bad" }); err == nil {
		t.Fatal("expected error for invalid DATABASE_URL scheme")
	}
}

func TestLoadConfigRejectsEqualKEKAndBlindIndexSecret(t *testing.T) {
	serverEnv := map[string]string{
		"DATABASE_URL":           "postgres://app_rw:secret@postgres:5432/treasury?sslmode=disable",
		"READ_DATABASE_URL":      "postgres://app_ro:secret@postgres:5432/treasury?sslmode=disable",
		"NATS_URL":               "nats://nats:4222",
		"KEK_KEY_ID":             "kek-1",
		"KEK_KEY_HEX":            testKEKHex,
		"BLIND_INDEX_SECRET_HEX": strings.ToUpper(testKEKHex),
		"JWT_SECRET":             "super-secret-hs256-jwt-key-1234",
		"WEBHOOK_SIGNING_SECRET": "super-secret-webhook-key-1234",
	}
	if _, err := config.LoadServerConfig(func(k string) string { return serverEnv[k] }); err == nil || !strings.Contains(err.Error(), "distinct") {
		t.Fatalf("expected distinct-secret error for server config, got %v", err)
	}

	workerEnv := map[string]string{
		"TRANSFERS_WORKER_DATABASE_URL": "postgres://transfers_worker:secret@postgres:5432/treasury?sslmode=disable",
		"LEDGER_WORKER_DATABASE_URL":    "postgres://ledger_worker:secret@postgres:5432/treasury?sslmode=disable",
		"NATS_URL":                      "nats://nats:4222",
		"KEK_KEY_ID":                    "kek-1",
		"KEK_KEY_HEX":                   testKEKHex,
		"BLIND_INDEX_SECRET_HEX":        strings.ToUpper(testKEKHex),
		"PAYMENT_PROVIDER_URL":          "http://mock-provider:8090",
		"NOTIFICATION_SERVICE_URL":      "http://mock-notifier:8091",
	}
	if _, err := config.LoadWorkerConfig(func(k string) string { return workerEnv[k] }); err == nil || !strings.Contains(err.Error(), "distinct") {
		t.Fatalf("expected distinct-secret error for worker config, got %v", err)
	}
}
