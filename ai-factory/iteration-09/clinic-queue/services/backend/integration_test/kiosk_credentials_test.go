//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

func TestKioskCredentialsIssueRotateAndPersistence(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	locationID := unique("clinic")
	credentialID := unique("cred")

	status, _ := env.request(http.MethodPost, "/kiosk-credentials", receptionistToken, map[string]any{
		"credentialId": credentialID, "kioskId": "kiosk-1", "locationId": locationID,
	}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("receptionist issue credential status = %d, want 403", status)
	}

	var issued struct {
		CredentialID string `json:"credentialId"`
		KioskID      string `json:"kioskId"`
		LocationID   string `json:"locationId"`
		KeyVersion   int64  `json:"keyVersion"`
		Secret       string `json:"secret"`
	}
	issueFlow := env.withFlow("issue-kiosk-credential")
	issueFlow.mustJSON(http.MethodPost, "/kiosk-credentials", adminToken, map[string]any{
		"credentialId": "  " + credentialID + "  ",
		"kioskId":      "  kiosk-1  ",
		"locationId":   "  " + locationID + "  ",
	}, nil, http.StatusCreated, &issued)
	if issued.Secret == "" || issued.KeyVersion != 1 || issued.CredentialID != credentialID || issued.KioskID != "kiosk-1" || issued.LocationID != locationID {
		t.Fatalf("unexpected issued credential: %+v", issued)
	}
	invalidIssueFlow := env.withFlow("issue-kiosk-credential-invalid-rejected")
	status, _ = invalidIssueFlow.request(http.MethodPost, "/kiosk-credentials", adminToken, map[string]any{
		"credentialId": unique("invalid-cred"), "kioskId": "   ", "locationId": locationID,
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid kiosk credential status = %d, want 400", status)
	}
	status, _ = env.request(http.MethodPost, "/kiosk-credentials", adminToken, map[string]any{
		"credentialId": credentialID, "kioskId": "kiosk-1", "locationId": locationID,
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("duplicate kiosk credential status = %d, want 409", status)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	issuedHash := shared.HashKioskSecret(env.cfg.KioskHMACKey, issued.Secret)
	assertKioskPersistence(t, ctx, pool, credentialID, "KioskCredentialIssued", issuedHash, issued.Secret)
	assertKioskProjectionHash(t, ctx, pool, credentialID, 1, issuedHash, issued.Secret)

	var metadata map[string]any
	env.mustJSON(http.MethodGet, "/kiosk-credentials/"+credentialID, adminToken, nil, nil, http.StatusOK, &metadata)
	if _, exists := metadata["secret"]; exists {
		t.Fatalf("credential metadata leaked secret: %v", metadata)
	}
	if _, exists := metadata["secretHash"]; exists {
		t.Fatalf("credential metadata leaked hash: %v", metadata)
	}

	rotateUnknownFlow := env.withFlow("rotate-unknown-kiosk-credential-rejected")
	status, _ = rotateUnknownFlow.request(http.MethodPost, "/kiosk-credentials/"+unique("missing")+"/rotate", adminToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("rotate unknown credential in flow status = %d, want 404", status)
	}
	status, _ = env.request(http.MethodPost, "/kiosk-credentials/"+unique("missing")+"/rotate", adminToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("rotate unknown credential status = %d, want 404", status)
	}

	var rotated struct {
		KeyVersion int64  `json:"keyVersion"`
		Secret     string `json:"secret"`
	}
	rotateFlow := env.withFlow("rotate-kiosk-credential")
	rotateFlow.mustJSON(http.MethodPost, "/kiosk-credentials/"+credentialID+"/rotate", adminToken, nil, nil, http.StatusOK, &rotated)
	if rotated.KeyVersion != 2 || rotated.Secret == "" || rotated.Secret == issued.Secret {
		t.Fatalf("unexpected rotated credential: %+v", rotated)
	}
	rotatedHash := shared.HashKioskSecret(env.cfg.KioskHMACKey, rotated.Secret)
	assertKioskPersistence(t, ctx, pool, credentialID, "KioskCredentialRotated", rotatedHash, issued.Secret, rotated.Secret)
	assertKioskProjectionHash(t, ctx, pool, credentialID, 2, rotatedHash, issued.Secret, rotated.Secret)
}

func assertKioskPersistence(t *testing.T, ctx context.Context, pool *pgxpool.Pool, credentialID, eventType, expectedHash string, rawSecrets ...string) {
	t.Helper()
	var payload []byte
	if err := pool.QueryRow(ctx, `
		SELECT payload FROM reception.events
		WHERE stream_type = 'KioskCredential' AND stream_id = $1 AND event_type = $2`,
		credentialID, eventType).Scan(&payload); err != nil {
		t.Fatalf("query %s event payload: %v", eventType, err)
	}
	if containsPlaintext(payload, rawSecrets...) {
		t.Fatalf("%s event leaked raw kiosk secret: %s", eventType, string(payload))
	}
	if !strings.Contains(string(payload), expectedHash) {
		t.Fatalf("%s event missing one-way secret hash", eventType)
	}
}

func assertKioskProjectionHash(t *testing.T, ctx context.Context, pool *pgxpool.Pool, credentialID string, wantVersion int64, expectedHash string, rawSecrets ...string) {
	t.Helper()
	var (
		storedHash string
		version    int64
	)
	if err := pool.QueryRow(ctx, `
		SELECT secret_hash, key_version FROM reception.kiosk_credentials
		WHERE credential_id = $1`, credentialID).Scan(&storedHash, &version); err != nil {
		t.Fatalf("query kiosk credential projection: %v", err)
	}
	if storedHash != expectedHash {
		t.Fatalf("stored secret_hash = %q, want HMAC %q", storedHash, expectedHash)
	}
	if version != wantVersion {
		t.Fatalf("stored key_version = %d, want %d", version, wantVersion)
	}
	if containsPlaintext([]byte(storedHash), rawSecrets...) {
		t.Fatalf("stored secret_hash leaked raw secret")
	}
}
