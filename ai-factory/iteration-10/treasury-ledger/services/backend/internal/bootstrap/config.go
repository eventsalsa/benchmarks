package bootstrap

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL            string
	NATSURL                string
	HTTPAddr               string
	KEKID                  string
	KEKKey                 []byte
	BlindIndexSecret       []byte
	WebhookSecret          []byte
	PaymentProviderURL     string
	NotificationGatewayURL string
	OperatorToken          string
	ControllerToken        string
	ComplianceOfficerToken string
	AuditorToken           string
	MaxPoolConns           int32
}

func LoadConfig(defaultAddr string, defaultMaxConns int32) (Config, error) {
	cfg := Config{
		DatabaseURL:            envOr("DATABASE_URL", "postgres://treasury:treasury@localhost:18232/treasury?sslmode=disable"),
		NATSURL:                envOr("NATS_URL", "nats://localhost:18222"),
		HTTPAddr:               envOr("HTTP_ADDR", defaultAddr),
		KEKID:                  envOr("TRANSFERS_KEK_ID", "kek-v1"),
		PaymentProviderURL:     envOr("PAYMENT_PROVIDER_BASE_URL", "http://localhost:18290"),
		NotificationGatewayURL: envOr("NOTIFICATION_GATEWAY_BASE_URL", "http://localhost:18290"),
		OperatorToken:          strings.TrimSpace(os.Getenv("OPERATOR_BEARER_TOKEN")),
		ControllerToken:        strings.TrimSpace(os.Getenv("CONTROLLER_BEARER_TOKEN")),
		ComplianceOfficerToken: strings.TrimSpace(os.Getenv("COMPLIANCE_OFFICER_BEARER_TOKEN")),
		AuditorToken:           strings.TrimSpace(os.Getenv("AUDITOR_BEARER_TOKEN")),
		MaxPoolConns:           defaultMaxConns,
	}

	if rawMax := strings.TrimSpace(os.Getenv("PG_MAX_CONNS")); rawMax != "" {
		n, err := strconv.ParseInt(rawMax, 10, 32)
		if err != nil || n <= 0 {
			return cfg, fmt.Errorf("invalid PG_MAX_CONNS %q", rawMax)
		}
		cfg.MaxPoolConns = int32(n)
	}

	if b64 := strings.TrimSpace(os.Getenv("TRANSFERS_KEK_KEY_BASE64")); b64 != "" {
		key, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(key) != 32 {
			return cfg, fmt.Errorf("TRANSFERS_KEK_KEY_BASE64 must be base64-encoded 32-byte key")
		}
		cfg.KEKKey = key
	} else {
		return cfg, fmt.Errorf("TRANSFERS_KEK_KEY_BASE64 is required")
	}

	cfg.BlindIndexSecret = []byte(strings.TrimSpace(os.Getenv("TRANSFERS_BLIND_INDEX_SECRET")))
	if len(cfg.BlindIndexSecret) == 0 {
		return cfg, fmt.Errorf("TRANSFERS_BLIND_INDEX_SECRET is required")
	}

	cfg.WebhookSecret = []byte(strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER_WEBHOOK_SECRET")))
	if len(cfg.WebhookSecret) == 0 {
		return cfg, fmt.Errorf("PAYMENT_PROVIDER_WEBHOOK_SECRET is required")
	}

	if cfg.OperatorToken == "" {
		return cfg, fmt.Errorf("OPERATOR_BEARER_TOKEN is required")
	}
	if cfg.ControllerToken == "" {
		return cfg, fmt.Errorf("CONTROLLER_BEARER_TOKEN is required")
	}
	if cfg.ComplianceOfficerToken == "" {
		return cfg, fmt.Errorf("COMPLIANCE_OFFICER_BEARER_TOKEN is required")
	}
	if cfg.AuditorToken == "" {
		return cfg, fmt.Errorf("AUDITOR_BEARER_TOKEN is required")
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
