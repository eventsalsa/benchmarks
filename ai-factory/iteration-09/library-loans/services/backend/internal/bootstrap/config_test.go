package bootstrap

import (
	"strings"
	"testing"
)

func TestParseConfigRejectsIdenticalKEKAndBlindIndexKey(t *testing.T) {
	key := "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE="
	t.Setenv(EnvDatabaseURL, "postgres://postgres:postgres@localhost:5432/lending")
	t.Setenv(EnvKEK, key)
	t.Setenv(EnvBlindIndex, key)
	t.Setenv(EnvAPITokens, `{"token":["lending:read","lending:write"]}`)

	_, err := ParseConfigFromEnv("api")
	if err == nil {
		t.Fatal("expected identical KEK and blind index key to be rejected")
	}
	if !strings.Contains(err.Error(), "distinct") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseConfigAcceptsDistinctKeys(t *testing.T) {
	t.Setenv(EnvDatabaseURL, "postgres://postgres:postgres@localhost:5432/lending")
	t.Setenv(EnvKEK, "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=")
	t.Setenv(EnvBlindIndex, "AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI=")
	t.Setenv(EnvAPITokens, `{"token":["lending:read","lending:write"]}`)

	cfg, err := ParseConfigFromEnv("api")
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	if cfg.HTTPAddr != DefaultHTTPAddr || len(cfg.APITokens) != 1 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
