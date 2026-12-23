package bootstrap

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	compliancedomain "example.com/treasury-ledger/internal/component/compliance/domain"
)

// Config contains runtime configuration for the backend buses and worker.
type Config struct {
	DatabaseURL                string
	PaymentProviderURL         string
	PaymentProviderAPIKey      string
	CustomerNotifierURL        string
	CustomerNotifierAPIKey     string
	ComplianceReviewThresholds map[string]int64
	KEKBase64                  string
	KEKID                      string
}

// LoadConfigFromEnv reads and validates full worker and bus configuration.
func LoadConfigFromEnv() (Config, error) {
	return loadConfigFromEnv(true)
}

// LoadServerConfigFromEnv reads and validates the configuration required to
// serve the REST API without worker-only outbound gateway settings.
func LoadServerConfigFromEnv() (Config, error) {
	return loadConfigFromEnv(false)
}

func loadConfigFromEnv(requireOutbound bool) (Config, error) {
	cfg := Config{
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		KEKBase64:   strings.TrimSpace(os.Getenv("TREASURY_KEK_B64")),
		KEKID:       strings.TrimSpace(os.Getenv("TREASURY_KEK_ID")),
	}
	if requireOutbound {
		cfg.PaymentProviderURL = strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER_URL"))
		cfg.PaymentProviderAPIKey = strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER_API_KEY"))
		cfg.CustomerNotifierURL = strings.TrimSpace(os.Getenv("CUSTOMER_NOTIFIER_URL"))
		cfg.CustomerNotifierAPIKey = strings.TrimSpace(os.Getenv("CUSTOMER_NOTIFIER_API_KEY"))
	}
	rawThresholds := strings.TrimSpace(os.Getenv("COMPLIANCE_REVIEW_THRESHOLDS"))
	if rawThresholds == "" {
		if requireOutbound {
			return Config{}, fmt.Errorf("COMPLIANCE_REVIEW_THRESHOLDS is required")
		}
	} else {
		thresholds, err := compliancedomain.ParseThresholds(rawThresholds)
		if err != nil {
			return Config{}, fmt.Errorf("COMPLIANCE_REVIEW_THRESHOLDS: %w", err)
		}
		cfg.ComplianceReviewThresholds = thresholds
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if requireOutbound {
		if cfg.PaymentProviderURL == "" {
			return Config{}, fmt.Errorf("PAYMENT_PROVIDER_URL is required")
		}
		if cfg.PaymentProviderAPIKey == "" {
			return Config{}, fmt.Errorf("PAYMENT_PROVIDER_API_KEY is required")
		}
		if cfg.CustomerNotifierURL == "" {
			return Config{}, fmt.Errorf("CUSTOMER_NOTIFIER_URL is required")
		}
		if cfg.CustomerNotifierAPIKey == "" {
			return Config{}, fmt.Errorf("CUSTOMER_NOTIFIER_API_KEY is required")
		}
	}
	if cfg.KEKBase64 == "" {
		return Config{}, fmt.Errorf("TREASURY_KEK_B64 is required")
	}
	if cfg.KEKID == "" {
		return Config{}, fmt.Errorf("TREASURY_KEK_ID is required")
	}
	decodedKEK, err := base64.StdEncoding.DecodeString(cfg.KEKBase64)
	if err != nil || len(decodedKEK) != 32 {
		return Config{}, fmt.Errorf("TREASURY_KEK_B64 must decode to 32 bytes")
	}
	return cfg, nil
}
