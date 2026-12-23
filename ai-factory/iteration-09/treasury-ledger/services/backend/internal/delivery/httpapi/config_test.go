package httpapi

import (
	"strings"
	"testing"
	"time"
)

func setValidHTTPConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PAYMENT_PROVIDER_WEBHOOK_SECRET", "webhook-secret")
	t.Setenv("TREASURY_API_TOKENS", `[{"token":"customer-token","principal_id":"11111111-1111-4111-8111-111111111111","role":"customer"}]`)
}

func TestLoadConfigPinsWebhookTolerance(t *testing.T) {
	setValidHTTPConfigEnv(t)
	t.Setenv("WEBHOOK_TOLERANCE_SECONDS", "999")
	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv: %v", err)
	}
	if cfg.WebhookTolerance != 300*time.Second {
		t.Fatalf("WebhookTolerance = %s, want 300s", cfg.WebhookTolerance)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
}

func TestLoadConfigRejectsDuplicateTokens(t *testing.T) {
	setValidHTTPConfigEnv(t)
	t.Setenv("TREASURY_API_TOKENS", `[
		{"token":"shared-token","principal_id":"11111111-1111-4111-8111-111111111111","role":"customer"},
		{"token":"shared-token","principal_id":"ledger-reader-1","role":"ledger_reader"}
	]`)
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "duplicate API token") {
		t.Fatalf("duplicate token error = %v, want duplicate error", err)
	}
}

func TestLoadConfigRequiresWebhookSecret(t *testing.T) {
	setValidHTTPConfigEnv(t)
	t.Setenv("PAYMENT_PROVIDER_WEBHOOK_SECRET", "")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "PAYMENT_PROVIDER_WEBHOOK_SECRET is required") {
		t.Fatalf("missing webhook secret error = %v, want required error", err)
	}
}
