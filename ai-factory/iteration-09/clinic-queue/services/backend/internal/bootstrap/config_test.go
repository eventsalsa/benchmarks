package bootstrap

import (
	"encoding/base64"
	"strings"
	"testing"
)

func testBase64Key(t *testing.T, seed byte) string {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = seed + byte(i)
	}
	return base64.StdEncoding.EncodeToString(key)
}

func TestParseTransitHistoricalKeys(t *testing.T) {
	encoded := testBase64Key(t, 7)
	keys, err := parseTransitHistoricalKeys(`{"reception-consultation-transit-v1":"` + encoded + `"}`)
	if err != nil {
		t.Fatalf("parseTransitHistoricalKeys: %v", err)
	}
	if len(keys) != 1 || len(keys["reception-consultation-transit-v1"]) != 32 {
		t.Fatalf("unexpected parsed keys: %v", keys)
	}
	if _, err := parseTransitHistoricalKeys(`{"":"` + encoded + `"}`); err == nil {
		t.Fatal("expected empty key id to fail")
	}
	if _, err := parseTransitHistoricalKeys(`{"old":"not-base64"}`); err == nil {
		t.Fatal("expected invalid base64 to fail")
	}
	if _, err := parseTransitHistoricalKeys(`{"old":"` + base64.StdEncoding.EncodeToString([]byte("short")) + `"}`); err == nil {
		t.Fatal("expected short key to fail")
	}
}

func TestValidateDatabaseSSL(t *testing.T) {
	for _, mode := range []string{"require", "verify-ca", "verify-full"} {
		if err := validateDatabaseSSL("postgres://user:pass@localhost:5432/clinic?sslmode=" + mode); err != nil {
			t.Fatalf("sslmode %s rejected: %v", mode, err)
		}
	}
	for _, mode := range []string{"disable", "prefer", "allow", ""} {
		url := "postgres://user:pass@localhost:5432/clinic"
		if mode != "" {
			url += "?sslmode=" + mode
		}
		if err := validateDatabaseSSL(url); err == nil {
			t.Fatalf("sslmode %q accepted", mode)
		}
	}
	if err := validateDatabaseSSL("mysql://user:pass@localhost/clinic?sslmode=require"); err == nil {
		t.Fatal("non-postgres scheme accepted")
	}
}

func TestLoadConfigFromEnvPoliciesAndHistoricalKeys(t *testing.T) {
	historical := testBase64Key(t, 9)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/clinic?sslmode=require")
	t.Setenv("DATABASE_REQUIRE_SSL", "")
	t.Setenv("PG_BOUNCER", "true")
	t.Setenv("KEK_RECEPTION_MASTER", testBase64Key(t, 1))
	t.Setenv("KEK_CONSULTATION_MASTER", testBase64Key(t, 2))
	t.Setenv("KEK_TRANSIT_MASTER", testBase64Key(t, 3))
	t.Setenv("KEK_TRANSIT_HISTORICAL", `{"reception-consultation-transit-v1":"`+historical+`"}`)
	t.Setenv("PATIENT_EMAIL_BIDX_HMAC_KEY", testBase64Key(t, 4))
	t.Setenv("KIOSK_CREDENTIAL_HMAC_KEY", testBase64Key(t, 5))
	t.Setenv("CLINIC_STAFF_TOKENS", `{"token":"Receptionist"}`)

	cfg, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv: %v", err)
	}
	if !cfg.RequireDatabaseSSL {
		t.Fatal("RequireDatabaseSSL default should be true")
	}
	if !cfg.PgBouncer {
		t.Fatal("PgBouncer should be parsed from PG_BOUNCER")
	}
	if len(cfg.TransitHistoricalKeys) != 1 {
		t.Fatalf("historical transit keys = %d, want 1", len(cfg.TransitHistoricalKeys))
	}
	if cfg.StaffTokens["token"] != "Receptionist" {
		t.Fatalf("unexpected staff token role: %q", cfg.StaffTokens["token"])
	}

	t.Setenv("DATABASE_REQUIRE_SSL", "not-a-bool")
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "DATABASE_REQUIRE_SSL") {
		t.Fatalf("invalid DATABASE_REQUIRE_SSL error = %v", err)
	}
	t.Setenv("DATABASE_REQUIRE_SSL", "")
	t.Setenv("CLINIC_STAFF_TOKENS", `{"token":"Nurse"}`)
	if _, err := LoadConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "Nurse") {
		t.Fatalf("unknown staff role error = %v", err)
	}
}
