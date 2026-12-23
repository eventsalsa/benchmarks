//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"clinicqueue.dev/backend/internal/bootstrap"
)

func TestConsultationEncryptionAtRestAndErasureAcrossContexts(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	patientID := unique("consult-erase")
	fullName := "Hidden Person"
	email := patientID + "@example.com"
	phone := "555-9999"
	notes := "Sensitive clinical notes"
	diagnosis := "Sensitive diagnosis"
	env.registerPatient(patientID, fullName, "1980-05-06", email, phone)
	waitForConsultationPatient(env, patientID, "registered")

	consultationID := unique("consult-erase")
	env.mustJSON(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": consultationID, "patientId": patientID, "clinicianId": "clinician-1", "notes": notes, "diagnosis": diagnosis,
	}, nil, http.StatusCreated, nil)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `SELECT event_type, payload FROM consultation.events WHERE stream_id IN ($1, $2)`, patientID, consultationID)
	if err != nil {
		t.Fatalf("query consultation events: %v", err)
	}
	eventCount := 0
	for rows.Next() {
		var eventType string
		var payload []byte
		if err := rows.Scan(&eventType, &payload); err != nil {
			t.Fatalf("scan consultation event: %v", err)
		}
		eventCount++
		if containsPlaintext(payload, fullName, email, phone, notes, diagnosis) {
			t.Fatalf("consultation event %s payload leaked plaintext: %s", eventType, string(payload))
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate consultation events: %v", err)
	}
	if eventCount != 2 {
		t.Fatalf("consultation event count = %d, want 2", eventCount)
	}

	var keyCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&keyCount); err != nil {
		t.Fatalf("query consultation keys: %v", err)
	}
	if keyCount == 0 {
		t.Fatalf("consultation patient key missing")
	}
	var summaryCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.consultation_summaries WHERE patient_id = $1`, patientID).Scan(&summaryCount); err != nil {
		t.Fatalf("query consultation summaries: %v", err)
	}
	if summaryCount != 1 {
		t.Fatalf("consultation summaries = %d, want 1", summaryCount)
	}

	started := time.Now()
	status, _ := env.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("erase status = %d, want 204", status)
	}
	waitForConsultationErasure(env, patientID)
	if elapsed := time.Since(started); elapsed > 30*time.Second {
		t.Fatalf("consultation erasure took %s, want under 30s", elapsed)
	}

	var profile struct {
		Status      string `json:"status"`
		FullName    string `json:"fullName"`
		DateOfBirth string `json:"dateOfBirth"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
	}
	env.mustJSON(http.MethodGet, "/consultation-patients/"+patientID, clinicianToken, nil, nil, http.StatusOK, &profile)
	if profile.Status != "erased" || profile.FullName != "" || profile.DateOfBirth != "" || profile.Email != "" || profile.Phone != "" {
		t.Fatalf("erased consultation profile not redacted: %+v", profile)
	}

	var detail struct {
		ConsultationID string `json:"consultationId"`
		PatientID      string `json:"patientId"`
		Notes          string `json:"notes"`
		Diagnosis      string `json:"diagnosis"`
		Status         string `json:"status"`
	}
	env.mustJSON(http.MethodGet, "/consultations/"+consultationID, clinicianToken, nil, nil, http.StatusOK, &detail)
	if detail.PatientID != patientID || detail.Notes != "" || detail.Diagnosis != "" || detail.Status != "erased" {
		t.Fatalf("erased consultation detail not redacted: %+v", detail)
	}

	var listed struct {
		Consultations []any `json:"consultations"`
	}
	env.mustJSON(http.MethodGet, "/patients/"+patientID+"/consultations", clinicianToken, nil, nil, http.StatusOK, &listed)
	if len(listed.Consultations) != 0 {
		t.Fatalf("consultations after erasure = %d, want 0", len(listed.Consultations))
	}
	status, _ = env.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": unique("after-erase"), "patientId": patientID, "clinicianId": "clinician-1", "notes": "notes", "diagnosis": "diagnosis",
	}, nil)
	if status != http.StatusGone {
		t.Fatalf("record after erasure status = %d, want 410", status)
	}

	var tombstones, keys, summaries int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys_tombstones WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&tombstones); err != nil {
		t.Fatalf("query consultation tombstones: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&keys); err != nil {
		t.Fatalf("query consultation keys after erase: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.consultation_summaries WHERE patient_id = $1`, patientID).Scan(&summaries); err != nil {
		t.Fatalf("query consultation summaries after erase: %v", err)
	}
	if tombstones != 1 || keys != 0 || summaries != 0 {
		t.Fatalf("post-erasure state tombstones=%d keys=%d summaries=%d, want 1/0/0", tombstones, keys, summaries)
	}
}
