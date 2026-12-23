//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReceptionErasureEncryptsAtRestAndAllowsEmailReuse(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("erase-patient")
	email := patientID + "@example.com"
	env.registerPatient(patientID, "Grace Hopper", "1906-12-09", email, "555-0199")

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	var payload []byte
	if err := pool.QueryRow(ctx, `SELECT payload FROM reception.events WHERE stream_id = $1 AND event_type = 'PatientRegistered'`, patientID).Scan(&payload); err != nil {
		t.Fatalf("query patient event: %v", err)
	}
	if containsPlaintext(payload, "Grace Hopper", "1906-12-09", email, "555-0199") {
		t.Fatalf("patient event payload leaked plaintext: %s", string(payload))
	}

	status, _ := env.request(http.MethodDelete, "/patients/"+patientID, receptionistToken, nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("erase with receptionist status = %d, want 403", status)
	}
	missingEraseFlow := env.withFlow("patient-erasure-not-found-rejected")
	status, _ = missingEraseFlow.request(http.MethodDelete, "/patients/"+unique("missing-erase"), privacyToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("erase missing patient status = %d, want 404", status)
	}
	eraseFlow := env.withFlow("patient-erasure")
	status, _ = eraseFlow.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("erase status = %d, want 204", status)
	}
	status, _ = env.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("repeat erase status = %d, want 204", status)
	}
	waitForConsultationErasure(env, patientID)

	var erased struct {
		PatientID string `json:"patientId"`
		Status    string `json:"status"`
		FullName  string `json:"fullName"`
		Email     string `json:"email"`
		Phone     string `json:"phone"`
	}
	env.mustJSON(http.MethodGet, "/patients/"+patientID, receptionistToken, nil, nil, http.StatusOK, &erased)
	if erased.Status != "erased" || erased.FullName != "" || erased.Email != "" || erased.Phone != "" {
		t.Fatalf("erased patient not redacted: %+v", erased)
	}

	var emailBidxIsNull bool
	if err := pool.QueryRow(ctx, `
		SELECT email_bidx IS NULL FROM reception.patient_directory
		WHERE patient_id = $1 AND status = 'erased'`, patientID).Scan(&emailBidxIsNull); err != nil {
		t.Fatalf("query erased patient directory: %v", err)
	}
	if !emailBidxIsNull {
		t.Fatalf("erased patient_directory.email_bidx must be SQL NULL")
	}

	var tombstoneCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reception.encryption_keys_tombstones WHERE scope = 'reception.patient' AND scope_id = $1`, patientID).Scan(&tombstoneCount); err != nil {
		t.Fatalf("query tombstone: %v", err)
	}
	if tombstoneCount != 1 {
		t.Fatalf("tombstone count = %d, want 1", tombstoneCount)
	}
	var keyCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reception.encryption_keys WHERE scope = 'reception.patient' AND scope_id = $1`, patientID).Scan(&keyCount); err != nil {
		t.Fatalf("query keys: %v", err)
	}
	if keyCount != 0 {
		t.Fatalf("key count after erasure = %d, want 0", keyCount)
	}

	status, _ = env.request(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": patientID, "fullName": "Grace Hopper", "dateOfBirth": "1906-12-09", "email": email, "phone": "555-0199",
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("re-register erased patient id status = %d, want 409", status)
	}

	newID := unique("reuse-patient")
	env.mustJSON(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": newID, "fullName": "Grace Hopper", "dateOfBirth": "1906-12-09", "email": email, "phone": "555-0199",
	}, nil, http.StatusCreated, nil)
}
