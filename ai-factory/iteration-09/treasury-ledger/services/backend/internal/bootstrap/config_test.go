package bootstrap

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func setValidConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/treasury")
	t.Setenv("PAYMENT_PROVIDER_URL", "http://provider.test")
	t.Setenv("PAYMENT_PROVIDER_API_KEY", "provider-api-key")
	t.Setenv("CUSTOMER_NOTIFIER_URL", "http://notifier.test")
	t.Setenv("CUSTOMER_NOTIFIER_API_KEY", "notifier-api-key")
	t.Setenv("COMPLIANCE_REVIEW_THRESHOLDS", "USD:1000000,EUR:1000000")
	t.Setenv("TREASURY_KEK_B64", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	t.Setenv("TREASURY_KEK_ID", "local-v1")
}

func TestLoadConfigRequiresKEKID(t *testing.T) {
	setValidConfigEnv(t)
	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv: %v", err)
	}
	if cfg.KEKID != "local-v1" {
		t.Fatalf("KEKID = %q, want local-v1", cfg.KEKID)
	}

	t.Setenv("TREASURY_KEK_ID", "")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "TREASURY_KEK_ID is required") {
		t.Fatalf("missing TREASURY_KEK_ID error = %v, want required error", err)
	}
}

func TestLoadConfigRequiresOutboundAPIKeys(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("PAYMENT_PROVIDER_API_KEY", "")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "PAYMENT_PROVIDER_API_KEY is required") {
		t.Fatalf("missing PAYMENT_PROVIDER_API_KEY error = %v, want required error", err)
	}

	setValidConfigEnv(t)
	t.Setenv("CUSTOMER_NOTIFIER_API_KEY", "")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "CUSTOMER_NOTIFIER_API_KEY is required") {
		t.Fatalf("missing CUSTOMER_NOTIFIER_API_KEY error = %v, want required error", err)
	}
}

func TestLoadServerConfigDoesNotRequireWorkerGateways(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("PAYMENT_PROVIDER_URL", "")
	t.Setenv("PAYMENT_PROVIDER_API_KEY", "")
	t.Setenv("CUSTOMER_NOTIFIER_URL", "")
	t.Setenv("CUSTOMER_NOTIFIER_API_KEY", "")
	cfg, err := LoadServerConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadServerConfigFromEnv: %v", err)
	}
	if cfg.DatabaseURL == "" || cfg.KEKBase64 == "" || cfg.KEKID != "local-v1" {
		t.Fatalf("unexpected server config: %+v", cfg)
	}
	if _, err := LoadConfigFromEnv(); err == nil {
		t.Fatal("worker config accepted missing outbound gateway configuration")
	}
}

func TestLoadComplianceThresholdConfiguration(t *testing.T) {
	setValidConfigEnv(t)
	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv: %v", err)
	}
	if cfg.ComplianceReviewThresholds["USD"] != 1000000 || cfg.ComplianceReviewThresholds["EUR"] != 1000000 {
		t.Fatalf("unexpected thresholds: %+v", cfg.ComplianceReviewThresholds)
	}

	setValidConfigEnv(t)
	t.Setenv("COMPLIANCE_REVIEW_THRESHOLDS", "")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "COMPLIANCE_REVIEW_THRESHOLDS is required") {
		t.Fatalf("missing threshold error = %v, want required error", err)
	}

	setValidConfigEnv(t)
	t.Setenv("PAYMENT_PROVIDER_URL", "")
	t.Setenv("PAYMENT_PROVIDER_API_KEY", "")
	t.Setenv("CUSTOMER_NOTIFIER_URL", "")
	t.Setenv("CUSTOMER_NOTIFIER_API_KEY", "")
	t.Setenv("COMPLIANCE_REVIEW_THRESHOLDS", "")
	if _, err := LoadServerConfigFromEnv(); err != nil {
		t.Fatalf("server config rejected optional threshold configuration: %v", err)
	}

	setValidConfigEnv(t)
	t.Setenv("COMPLIANCE_REVIEW_THRESHOLDS", "USD:0")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "COMPLIANCE_REVIEW_THRESHOLDS") {
		t.Fatalf("malformed threshold worker error = %v", err)
	}
	if _, err := LoadServerConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "COMPLIANCE_REVIEW_THRESHOLDS") {
		t.Fatalf("malformed threshold server error = %v", err)
	}
}
