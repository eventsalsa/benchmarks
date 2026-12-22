package bootstrap

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultHTTPAddr      = ":8080"
	defaultBankBaseURL   = "http://localhost:8081"
	minDatabasePoolConns = 16
	defaultDatabasePool  = minDatabasePoolConns
	envDatabaseURL       = "TREASURY_DATABASE_URL"
	envHTTPAddr          = "TREASURY_HTTP_ADDR"
	envBankBaseURL       = "TREASURY_BANK_BASE_URL"
	envBankWebhookSecret = "TREASURY_BANK_WEBHOOK_SECRET"
	envAuthTokens        = "TREASURY_AUTH_TOKENS"
	envDatabaseMaxConns  = "TREASURY_DB_MAX_CONNS"
	roleEmployee         = "employee"
	roleManager          = "manager"
	roleFinanceOps       = "finance_ops"
)

// AuthEntry describes one statically configured caller identity.
type AuthEntry struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

// Config contains runtime settings for server and worker entrypoints.
type Config struct {
	Tokens            map[string]AuthEntry
	DatabaseURL       string
	HTTPAddr          string
	BankBaseURL       string
	BankWebhookSecret string
	MaxDatabaseConns  int32
}

// LoadConfig reads configuration from process environment variables.
func LoadConfig() (Config, error) {
	return LoadConfigFromEnv(os.Getenv)
}

// LoadConfigFromEnv parses and validates runtime configuration from getenv.
func LoadConfigFromEnv(getenv func(string) string) (Config, error) {
	databaseURL := strings.TrimSpace(getenv(envDatabaseURL))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("%s is required", envDatabaseURL)
	}

	httpAddr := strings.TrimSpace(getenv(envHTTPAddr))
	if httpAddr == "" {
		httpAddr = defaultHTTPAddr
	}

	bankBaseURL := strings.TrimSpace(getenv(envBankBaseURL))
	if bankBaseURL == "" {
		bankBaseURL = defaultBankBaseURL
	}

	maxConns, err := parseMaxConns(getenv(envDatabaseMaxConns))
	if err != nil {
		return Config{}, err
	}

	tokens, err := parseAuthTokens(getenv(envAuthTokens))
	if err != nil {
		return Config{}, err
	}

	return Config{
		DatabaseURL:       databaseURL,
		HTTPAddr:          httpAddr,
		BankBaseURL:       bankBaseURL,
		BankWebhookSecret: getenv(envBankWebhookSecret),
		MaxDatabaseConns:  maxConns,
		Tokens:            tokens,
	}, nil
}

func parseMaxConns(raw string) (int32, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultDatabasePool, nil
	}

	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", envDatabaseMaxConns, err)
	}
	if parsed < minDatabasePoolConns {
		return 0, fmt.Errorf("%s must be at least %d", envDatabaseMaxConns, minDatabasePoolConns)
	}
	return int32(parsed), nil
}

func parseAuthTokens(raw string) (map[string]AuthEntry, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%s is required", envAuthTokens)
	}

	var tokens map[string]AuthEntry
	if err := json.Unmarshal([]byte(trimmed), &tokens); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", envAuthTokens, err)
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("%s must define at least one token", envAuthTokens)
	}

	for token, entry := range tokens {
		if strings.TrimSpace(token) == "" {
			return nil, fmt.Errorf("%s contains an empty token", envAuthTokens)
		}
		if strings.TrimSpace(entry.ID) == "" {
			return nil, fmt.Errorf("%s token entry requires an id", envAuthTokens)
		}
		if !isValidRole(entry.Role) {
			return nil, fmt.Errorf("%s token entry has invalid role %q", envAuthTokens, entry.Role)
		}
	}
	return tokens, nil
}

func isValidRole(role string) bool {
	return role == roleEmployee || role == roleManager || role == roleFinanceOps
}
