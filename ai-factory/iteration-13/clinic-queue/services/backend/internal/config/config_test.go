package config_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/example/clinic-queue/services/backend/internal/config"
)

func validEnv(t *testing.T) map[string]string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen ed25519: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal pubkey: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	kek := base64.StdEncoding.EncodeToString(make([]byte, 32))
	bidx := base64.StdEncoding.EncodeToString(make([]byte, 32))
	pepper := base64.StdEncoding.EncodeToString(make([]byte, 32))
	return map[string]string{
		"DATABASE_URL":                      "postgres://app_rw:secret-rw@localhost/db",
		"DATABASE_RO_URL":                   "postgres://app_ro:secret-ro@localhost/db",
		"RECEPTION_WORKER_DATABASE_URL":     "postgres://rec_w:secret-rec@localhost/db",
		"CONSULTATIONS_WORKER_DATABASE_URL": "postgres://con_w:secret-con@localhost/db",
		"NATS_URL":                          "nats://secret-nats@localhost:4222",
		"KEK_RING_JSON":                     `{"k1":"` + kek + `"}`,
		"KEK_CURRENT_ID":                    "k1",
		"BLIND_INDEX_HMAC_KEY":              bidx,
		"KIOSK_CREDENTIAL_PEPPER":           pepper,
		"AUTH_PUBLIC_KEY_PEM":               pubPEM,
		"AUTH_ISSUER":                       "clinic-auth",
		"AUTH_AUDIENCE":                     "clinic-queue",
	}
}

func TestLoadServerFrom_ValidAndRedacted(t *testing.T) {
	env := validEnv(t)
	cfg, err := config.LoadServerFrom(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := cfg.String()
	for _, needle := range []string{"secret-rw", "secret-ro", "secret-rec", "secret-con", "secret-nats"} {
		if strings.Contains(s, needle) {
			t.Fatalf("secret %q leaked in String(): %s", needle, s)
		}
	}
	if cfg.LogValue().Kind() != slog.KindGroup {
		t.Fatalf("expected group LogValue")
	}
}

func TestLoadServerFrom_MissingRequiredAccumulatesErrors(t *testing.T) {
	_, err := config.LoadServerFrom(func(string) (string, bool) { return "", false })
	if err == nil {
		t.Fatal("expected error for empty env")
	}
	for _, target := range []error{
		config.ErrMissingDatabaseURL,
		config.ErrMissingDatabaseROURL,
		config.ErrMissingReceptionWorkerDatabaseURL,
		config.ErrMissingConsultWorkerDatabaseURL,
		config.ErrMissingNATSURL,
		config.ErrMissingKEKRing,
		config.ErrMissingKEKCurrentID,
		config.ErrMissingBlindIndexKey,
		config.ErrMissingKioskPepper,
		config.ErrMissingAuthPublicKey,
		config.ErrMissingAuthIssuer,
		config.ErrMissingAuthAudience,
	} {
		if !errors.Is(err, target) {
			t.Errorf("expected error containing %v, got %v", target, err)
		}
	}
}

func TestLoadServerFrom_KeyCacheTTLBoundedAt5s(t *testing.T) {
	for _, valid := range []string{"1s", "5s"} {
		env := validEnv(t)
		env["KEY_CACHE_TTL"] = valid
		if _, err := config.LoadServerFrom(func(k string) (string, bool) { v, ok := env[k]; return v, ok }); err != nil {
			t.Errorf("expected KEY_CACHE_TTL=%s valid, got %v", valid, err)
		}
	}
	for _, invalid := range []string{"0s", "-1s", "6s", "30s", "60s", "bogus"} {
		env := validEnv(t)
		env["KEY_CACHE_TTL"] = invalid
		_, err := config.LoadServerFrom(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
		if !errors.Is(err, config.ErrInvalidCacheTTL) {
			t.Errorf("expected ErrInvalidCacheTTL for KEY_CACHE_TTL=%s, got %v", invalid, err)
		}
	}
}
