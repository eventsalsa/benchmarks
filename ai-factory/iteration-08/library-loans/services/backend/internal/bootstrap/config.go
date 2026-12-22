package bootstrap

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Role names shared by configured auth tokens.
const (
	RoleLibrarian = "librarian"
	RolePatron    = "patron"
)

// Default configuration values.
const (
	DefaultHTTPAddr               = ":8080"
	DefaultDatabaseURL            = "postgres://lending:lending@localhost:5432/lending?sslmode=disable"
	DefaultKEKID                  = "lending-outbox-v1"
	DefaultForwarderTopic         = "lending.forwarder"
	DefaultForwarderPollInterval  = 100 * time.Millisecond
	DefaultDBMaxConns             = int32(10)
	DefaultKEKCacheTTL            = 30 * time.Second
	DefaultKEKCacheMaxEntries     = 1000
	DefaultLibrarianToken         = "librarian-token"
	DefaultPatronAToken           = "patron-a-token"
	DefaultPatronBToken           = "patron-b-token"
	DefaultLibrarianSubjectID     = "00000000-0000-4000-8000-000000000001"
	DefaultPatronASubjectID       = "00000000-0000-4000-8000-000000000011"
	DefaultPatronBSubjectID       = "00000000-0000-4000-8000-000000000012"
	defaultDevelopmentKEKBytesRaw = "0123456789abcdef0123456789abcdef"
)

// AuthToken maps a configured opaque bearer token to a role and subject identifier.
type AuthToken struct {
	Role      string `json:"role"`
	SubjectID string `json:"subject_id"`
}

// Config holds runtime configuration for the lending service.
type Config struct {
	DatabaseURL           string
	HTTPAddr              string
	KEKBase64             string
	KEKID                 string
	KEKCacheTTL           time.Duration
	KEKCacheMaxEntries    int
	DBMaxConns            int32
	ForwarderTopic        string
	ForwarderPollInterval time.Duration
	AuthTokens            map[string]AuthToken
}

// DefaultConfig returns local development defaults, including documented dev tokens.
func DefaultConfig() Config {
	return Config{
		DatabaseURL:           DefaultDatabaseURL,
		HTTPAddr:              DefaultHTTPAddr,
		KEKBase64:             base64.StdEncoding.EncodeToString([]byte(defaultDevelopmentKEKBytesRaw)),
		KEKID:                 DefaultKEKID,
		KEKCacheTTL:           DefaultKEKCacheTTL,
		KEKCacheMaxEntries:    DefaultKEKCacheMaxEntries,
		DBMaxConns:            DefaultDBMaxConns,
		ForwarderTopic:        DefaultForwarderTopic,
		ForwarderPollInterval: DefaultForwarderPollInterval,
		AuthTokens: map[string]AuthToken{
			DefaultLibrarianToken: {Role: RoleLibrarian, SubjectID: DefaultLibrarianSubjectID},
			DefaultPatronAToken:   {Role: RolePatron, SubjectID: DefaultPatronASubjectID},
			DefaultPatronBToken:   {Role: RolePatron, SubjectID: DefaultPatronBSubjectID},
		},
	}
}

// LoadConfigFromEnv loads Config from LENDING_* environment variables over defaults.
func LoadConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()
	if value := strings.TrimSpace(os.Getenv("LENDING_DATABASE_URL")); value != "" {
		cfg.DatabaseURL = value
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_HTTP_ADDR")); value != "" {
		cfg.HTTPAddr = value
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_KEK_BASE64")); value != "" {
		cfg.KEKBase64 = value
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_KEK_ID")); value != "" {
		cfg.KEKID = value
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_KEK_CACHE_TTL")); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("parse LENDING_KEK_CACHE_TTL: %w", err)
		}
		cfg.KEKCacheTTL = parsed
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_KEK_CACHE_MAX_ENTRIES")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return Config{}, fmt.Errorf("parse LENDING_KEK_CACHE_MAX_ENTRIES: %w", err)
		}
		cfg.KEKCacheMaxEntries = parsed
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_DB_MAX_CONNS")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return Config{}, fmt.Errorf("parse LENDING_DB_MAX_CONNS: %w", err)
		}
		cfg.DBMaxConns = int32(parsed)
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_FORWARDER_TOPIC")); value != "" {
		cfg.ForwarderTopic = value
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_FORWARDER_POLL_INTERVAL")); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return Config{}, fmt.Errorf("parse LENDING_FORWARDER_POLL_INTERVAL: %w", err)
		}
		cfg.ForwarderPollInterval = parsed
	}
	if value := strings.TrimSpace(os.Getenv("LENDING_AUTH_TOKENS")); value != "" {
		var tokens map[string]AuthToken
		if err := json.Unmarshal([]byte(value), &tokens); err != nil {
			return Config{}, fmt.Errorf("parse LENDING_AUTH_TOKENS: %w", err)
		}
		cfg.AuthTokens = tokens
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks Config invariants.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("database url is required")
	}
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return fmt.Errorf("http addr is required")
	}
	if strings.TrimSpace(c.KEKID) == "" {
		return fmt.Errorf("kek id is required")
	}
	if _, err := c.KEK(); err != nil {
		return err
	}
	if c.KEKCacheTTL <= 0 {
		return fmt.Errorf("kek cache ttl must be positive")
	}
	if c.KEKCacheMaxEntries <= 0 {
		return fmt.Errorf("kek cache max entries must be positive")
	}
	if c.DBMaxConns <= 0 {
		return fmt.Errorf("db max conns must be positive")
	}
	if strings.TrimSpace(c.ForwarderTopic) == "" {
		return fmt.Errorf("forwarder topic is required")
	}
	if c.ForwarderPollInterval <= 0 {
		return fmt.Errorf("forwarder poll interval must be positive")
	}
	if len(c.AuthTokens) == 0 {
		return fmt.Errorf("at least one auth token is required")
	}
	for token, principal := range c.AuthTokens {
		if strings.TrimSpace(token) == "" {
			return fmt.Errorf("auth token must not be empty")
		}
		if strings.TrimSpace(principal.SubjectID) == "" {
			return fmt.Errorf("auth token %q subject_id is required", token)
		}
		switch principal.Role {
		case RoleLibrarian:
		case RolePatron:
			if _, err := uuid.Parse(principal.SubjectID); err != nil {
				return fmt.Errorf("patron token %q subject_id must be a UUID: %w", token, err)
			}
		default:
			return fmt.Errorf("auth token %q has unsupported role %q", token, principal.Role)
		}
	}
	return nil
}

// KEK decodes the 32-byte KEK material.
func (c Config) KEK() ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(c.KEKBase64))
	if err != nil {
		return nil, fmt.Errorf("decode KEK base64: %w", err)
	}
	if len(raw) != 32 {
		return nil, fmt.Errorf("KEK must decode to 32 bytes, got %d", len(raw))
	}
	return raw, nil
}
