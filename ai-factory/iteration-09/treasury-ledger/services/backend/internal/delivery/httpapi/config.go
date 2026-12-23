package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
	"uuid"
)

// Config contains runtime configuration owned by the HTTP delivery adapter.
type Config struct {
	HTTPAddr                     string
	APIUsers                     []TokenUser
	PaymentProviderWebhookSecret string
	WebhookTolerance             time.Duration
}

type tokenEnv struct {
	Token       string `json:"token"`
	PrincipalID string `json:"principal_id"`
	Role        string `json:"role"`
}

// LoadConfigFromEnv reads and validates HTTP delivery configuration.
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		HTTPAddr:                     envOr("HTTP_ADDR", ":8080"),
		PaymentProviderWebhookSecret: os.Getenv("PAYMENT_PROVIDER_WEBHOOK_SECRET"),
		WebhookTolerance:             300 * time.Second,
	}
	if cfg.PaymentProviderWebhookSecret == "" {
		return Config{}, fmt.Errorf("PAYMENT_PROVIDER_WEBHOOK_SECRET is required")
	}

	usersJSON := strings.TrimSpace(os.Getenv("TREASURY_API_TOKENS"))
	if usersJSON == "" {
		return Config{}, fmt.Errorf("TREASURY_API_TOKENS is required")
	}
	var rawUsers []tokenEnv
	if err := json.Unmarshal([]byte(usersJSON), &rawUsers); err != nil {
		return Config{}, fmt.Errorf("TREASURY_API_TOKENS must be a JSON array: %w", err)
	}
	if len(rawUsers) == 0 {
		return Config{}, fmt.Errorf("TREASURY_API_TOKENS must contain at least one user")
	}
	cfg.APIUsers = make([]TokenUser, 0, len(rawUsers))
	seenTokens := make(map[string]struct{}, len(rawUsers))
	for _, raw := range rawUsers {
		user := TokenUser(raw)
		if user.Token == "" || user.PrincipalID == "" {
			return Config{}, fmt.Errorf("each API token requires token and principal_id")
		}
		if _, duplicate := seenTokens[user.Token]; duplicate {
			return Config{}, fmt.Errorf("duplicate API token configured")
		}
		seenTokens[user.Token] = struct{}{}
		if user.Role == RoleCustomer {
			if _, err := uuid.Parse(user.PrincipalID); err != nil {
				return Config{}, fmt.Errorf("customer principal_id must be a UUID")
			}
		}
		cfg.APIUsers = append(cfg.APIUsers, user)
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
