package bootstrap

import (
	"testing"
)

func TestLoadConfigFromEnvValidatesDefaultsAndTokens(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		envDatabaseURL:       "postgres://user:pass@localhost/db",
		envAuthTokens:        `{"token-1":{"id":"emp-1","role":"employee"},"token-2":{"id":"mgr-1","role":"manager"}}`,
		envBankWebhookSecret: "secret",
	}
	cfg, err := LoadConfigFromEnv(func(key string) string { return env[key] })
	if err != nil {
		t.Fatalf("LoadConfigFromEnv: %v", err)
	}
	if cfg.HTTPAddr != defaultHTTPAddr {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, defaultHTTPAddr)
	}
	if cfg.BankBaseURL != defaultBankBaseURL {
		t.Fatalf("BankBaseURL = %q, want %q", cfg.BankBaseURL, defaultBankBaseURL)
	}
	if cfg.MaxDatabaseConns != defaultDatabasePool {
		t.Fatalf("MaxDatabaseConns = %d, want %d", cfg.MaxDatabaseConns, defaultDatabasePool)
	}
	if len(cfg.Tokens) != 2 {
		t.Fatalf("tokens = %d, want 2", len(cfg.Tokens))
	}
}

func TestLoadConfigFromEnvRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	validTokens := `{"token-1":{"id":"emp-1","role":"employee"}}`
	cases := []struct {
		name string
		env  map[string]string
	}{
		{name: "missing database url", env: map[string]string{envAuthTokens: validTokens}},
		{name: "missing tokens", env: map[string]string{envDatabaseURL: "postgres://localhost/db"}},
		{name: "empty tokens", env: map[string]string{envDatabaseURL: "postgres://localhost/db", envAuthTokens: `{}`}},
		{name: "invalid role", env: map[string]string{
			envDatabaseURL: "postgres://localhost/db",
			envAuthTokens:  `{"token-1":{"id":"emp-1","role":"admin"}}`,
		}},
		{name: "pool below minimum", env: map[string]string{
			envDatabaseURL:      "postgres://localhost/db",
			envAuthTokens:       validTokens,
			envDatabaseMaxConns: "15",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := LoadConfigFromEnv(func(key string) string { return tc.env[key] }); err == nil {
				t.Fatal("expected validation error, got nil")
			}
		})
	}
}
