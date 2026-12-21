//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func TestBillingKeyRotationKeepsHistoricalCiphertextDecryptable(t *testing.T) {
	ctx := context.Background()
	_, _, consultationID := setupOpenedConsultation(t, "billing-rotate")
	billingRef := "bill-pinned-secret"
	expectStatus(t, startConsultation(t, "", consultationID, "clinician-1", billingRef), http.StatusNoContent)
	if got := getConsultationJSON(t, consultationID)["billing_ref"]; got != billingRef {
		t.Fatalf("billing_ref before rotation = %v, want %q", got, billingRef)
	}

	rotateOnce := func(wantVersion int) {
		t.Helper()
		resp := callAPI(t, http.MethodPost, "/v1/consultation-billing/"+consultationID+"/rotate", rest.RoleClinician, "", "{}")
		body := expectStatus(t, resp, http.StatusOK)
		var payload struct {
			ConsultationID string `json:"consultation_id"`
			KeyVersion     int    `json:"key_version"`
		}
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatalf("decode rotate response %q: %v", body, err)
		}
		if payload.ConsultationID != consultationID || payload.KeyVersion != wantVersion {
			t.Fatalf("rotate response = %+v, want consultation=%s version=%d", payload, consultationID, wantVersion)
		}
		if got := getConsultationJSON(t, consultationID)["billing_ref"]; got != billingRef {
			t.Fatalf("billing_ref after rotation = %v, want %q", got, billingRef)
		}
	}
	rotateOnce(2)
	rotateOnce(3)

	var keyRows, activeRows, revokedRows, tombstoneRows int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE revoked_at IS NULL),
		       COUNT(*) FILTER (WHERE revoked_at IS NOT NULL)
		FROM infrastructure.encryption_keys
		WHERE scope = 'consultation' AND scope_id = $1`, consultationID).Scan(&keyRows, &activeRows, &revokedRows); err != nil {
		t.Fatalf("query rotated consultation keys: %v", err)
	}
	if keyRows != 3 || activeRows != 1 || revokedRows != 2 {
		t.Fatalf("consultation key rows = %d active = %d revoked = %d, want 3/1/2", keyRows, activeRows, revokedRows)
	}
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones
		WHERE scope = 'consultation' AND scope_id = $1`, consultationID).Scan(&tombstoneRows); err != nil {
		t.Fatalf("query consultation tombstones: %v", err)
	}
	if tombstoneRows != 0 {
		t.Fatalf("consultation tombstones = %d, want 0", tombstoneRows)
	}
}
