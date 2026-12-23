package bootstrap

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const (
	DefaultHTTPAddr = ":8080"
	EnvDatabaseURL  = "LENDING_DATABASE_URL"
	EnvKEK          = "LENDING_KEK"
	EnvBlindIndex   = "LENDING_BLIND_INDEX_KEY"
	EnvAPITokens    = "LENDING_API_TOKENS" // #nosec G101 -- environment variable name, not a credential.
	EnvHTTPAddr     = "LENDING_HTTP_ADDR"
)

// Config contains runtime settings for the lending service.
type Config struct {
	DatabaseURL   string
	KEK           string
	BlindIndexKey string
	APITokens     map[string][]string
	HTTPAddr      string
}

// ParseConfigFromEnv loads configuration from environment variables, requiring write tokens unless in worker mode.
func ParseConfigFromEnv(mode string) (Config, error) {
	cfg := Config{
		DatabaseURL:   strings.TrimSpace(os.Getenv(EnvDatabaseURL)),
		KEK:           strings.TrimSpace(os.Getenv(EnvKEK)),
		BlindIndexKey: strings.TrimSpace(os.Getenv(EnvBlindIndex)),
		HTTPAddr:      strings.TrimSpace(os.Getenv(EnvHTTPAddr)),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("%s is required", EnvDatabaseURL)
	}
	if cfg.KEK == "" {
		return Config{}, fmt.Errorf("%s is required", EnvKEK)
	}
	if cfg.BlindIndexKey == "" {
		return Config{}, fmt.Errorf("%s is required", EnvBlindIndex)
	}
	if err := validateKeyMaterial(cfg.KEK, cfg.BlindIndexKey); err != nil {
		return Config{}, err
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = DefaultHTTPAddr
	}
	tokensRaw := strings.TrimSpace(os.Getenv(EnvAPITokens))
	if tokensRaw == "" {
		if mode != "worker" {
			return Config{}, fmt.Errorf("%s is required in %s mode", EnvAPITokens, mode)
		}
		cfg.APITokens = map[string][]string{}
		return cfg, nil
	}
	tokens := map[string][]string{}
	if err := json.Unmarshal([]byte(tokensRaw), &tokens); err != nil {
		return Config{}, fmt.Errorf("%s must be a JSON object mapping tokens to scope arrays: %w", EnvAPITokens, err)
	}
	cfg.APITokens = tokens
	return cfg, nil
}

func validateKeyMaterial(kekBase64, blindIndexKeyBase64 string) error {
	kekBytes, err := decodeConfigKey(kekBase64, EnvKEK)
	if err != nil {
		return err
	}
	blindIndexBytes, err := decodeConfigKey(blindIndexKeyBase64, EnvBlindIndex)
	if err != nil {
		return err
	}
	if bytes.Equal(kekBytes, blindIndexBytes) {
		return fmt.Errorf("%s must be distinct from %s", EnvBlindIndex, EnvKEK)
	}
	return nil
}

func decodeConfigKey(encoded, envName string) ([]byte, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("%s must be valid base64: %w", envName, err)
	}
	if len(decoded) != 32 {
		return nil, fmt.Errorf("%s must decode to 32 bytes", envName)
	}
	return decoded, nil
}
