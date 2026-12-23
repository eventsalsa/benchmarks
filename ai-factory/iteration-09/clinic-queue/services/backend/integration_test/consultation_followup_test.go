//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestConsultationFollowUpSchedulingAndErasureGuard(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("followup-patient")
	env.registerPatient(patientID, "Katherine Johnson", "1918-08-26", patientID+"@example.com", "555-0404")
	waitForConsultationPatient(env, patientID, "registered")

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	scheduledFor := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Second)
	followUpID := unique("followup")
	var created struct {
		FollowUpID   string    `json:"followUpId"`
		PatientID    string    `json:"patientId"`
		ClinicianID  string    `json:"clinicianId"`
		ScheduledFor time.Time `json:"scheduledFor"`
		ScheduledAt  time.Time `json:"scheduledAt"`
	}
	scheduleFlow := env.withFlow("schedule-follow-up")
	scheduleFlow.mustJSON(http.MethodPost, "/follow-ups", clinicianToken, map[string]any{
		"followUpId":   "  " + followUpID + "  ",
		"patientId":    "  " + patientID + "  ",
		"clinicianId":  " clinician-1 ",
		"scheduledFor": scheduledFor,
	}, nil, http.StatusCreated, &created)
	if created.FollowUpID != followUpID || created.PatientID != patientID || created.ClinicianID != "clinician-1" {
		t.Fatalf("follow-up not trimmed/persisted correctly: %+v", created)
	}
	if !created.ScheduledFor.Equal(scheduledFor) || created.ScheduledAt.IsZero() {
		t.Fatalf("unexpected follow-up timestamps: %+v", created)
	}

	status, _ := env.request(http.MethodGet, "/follow-ups/"+followUpID, "", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("follow-up without token status = %d, want 401", status)
	}
	status, _ = env.request(http.MethodPost, "/follow-ups", receptionistToken, map[string]any{
		"patientId": patientID, "clinicianId": "clinician-1", "scheduledFor": scheduledFor,
	}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("follow-up with receptionist token status = %d, want 403", status)
	}

	var fetched struct {
		FollowUpID   string    `json:"followUpId"`
		PatientID    string    `json:"patientId"`
		ScheduledFor time.Time `json:"scheduledFor"`
	}
	env.mustJSON(http.MethodGet, "/follow-ups/"+followUpID, clinicianToken, nil, nil, http.StatusOK, &fetched)
	if fetched.FollowUpID != followUpID || fetched.PatientID != patientID || !fetched.ScheduledFor.Equal(scheduledFor) {
		t.Fatalf("unexpected fetched follow-up: %+v", fetched)
	}

	var listed struct {
		FollowUps []struct {
			FollowUpID string `json:"followUpId"`
		} `json:"followUps"`
	}
	env.mustJSON(http.MethodGet, "/patients/"+patientID+"/follow-ups", clinicianToken, nil, nil, http.StatusOK, &listed)
	if len(listed.FollowUps) != 1 || listed.FollowUps[0].FollowUpID != followUpID {
		t.Fatalf("unexpected follow-up list: %+v", listed)
	}

	status, _ = env.request(http.MethodPost, "/follow-ups", clinicianToken, map[string]any{
		"followUpId": followUpID, "patientId": patientID, "clinicianId": "clinician-1", "scheduledFor": scheduledFor,
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("duplicate follow-up status = %d, want 409", status)
	}

	invalidFlow := env.withFlow("schedule-follow-up-invalid-rejected")
	status, _ = invalidFlow.request(http.MethodPost, "/follow-ups", clinicianToken, map[string]any{
		"followUpId": unique("invalid-followup"), "patientId": patientID, "clinicianId": "clinician-1",
		"scheduledFor": time.Now().UTC().Add(-time.Hour),
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid follow-up status = %d, want 400", status)
	}

	missingPatientID := unique("missing-followup-patient")
	missingFlow := env.withFlow("schedule-follow-up-unknown-patient-rejected")
	status, _ = missingFlow.request(http.MethodPost, "/follow-ups", clinicianToken, map[string]any{
		"followUpId": unique("missing-patient-followup"), "patientId": missingPatientID, "clinicianId": "clinician-1", "scheduledFor": scheduledFor,
	}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("missing patient follow-up status = %d, want 404", status)
	}
	var missingDirectory, missingEvents, missingKeys int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.consultation_patient_directory WHERE patient_id = $1`, missingPatientID).Scan(&missingDirectory); err != nil {
		t.Fatalf("query missing directory: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_type = 'ConsultationPatient' AND stream_id = $1`, missingPatientID).Scan(&missingEvents); err != nil {
		t.Fatalf("query missing events: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, missingPatientID).Scan(&missingKeys); err != nil {
		t.Fatalf("query missing keys: %v", err)
	}
	if missingDirectory != 0 || missingEvents != 0 || missingKeys != 0 {
		t.Fatalf("follow-up for missing patient recreated state: directory=%d events=%d keys=%d", missingDirectory, missingEvents, missingKeys)
	}

	status, _ = env.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("erase patient status = %d, want 204", status)
	}
	waitForConsultationErasure(env, patientID)

	status, _ = env.request(http.MethodGet, "/follow-ups/"+followUpID, clinicianToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("follow-up after erasure status = %d, want 404", status)
	}
	var erasedList struct {
		FollowUps []any `json:"followUps"`
	}
	env.mustJSON(http.MethodGet, "/patients/"+patientID+"/follow-ups", clinicianToken, nil, nil, http.StatusOK, &erasedList)
	if len(erasedList.FollowUps) != 0 {
		t.Fatalf("follow-ups after erasure = %d, want 0", len(erasedList.FollowUps))
	}

	erasedFlow := env.withFlow("schedule-follow-up-erased-patient-rejected")
	status, _ = erasedFlow.request(http.MethodPost, "/follow-ups", clinicianToken, map[string]any{
		"followUpId": unique("erased-followup"), "patientId": patientID, "clinicianId": "clinician-1", "scheduledFor": scheduledFor,
	}, nil)
	if status != http.StatusGone {
		t.Fatalf("erased patient follow-up status = %d, want 410", status)
	}

	var directoryStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM consultation.consultation_patient_directory WHERE patient_id = $1`, patientID).Scan(&directoryStatus); err != nil {
		t.Fatalf("query erased directory: %v", err)
	}
	var followUps, keys, tombstones, patientEvents int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.follow_up_schedule WHERE patient_id = $1`, patientID).Scan(&followUps); err != nil {
		t.Fatalf("query follow-ups after erase: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&keys); err != nil {
		t.Fatalf("query keys after erase: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys_tombstones WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&tombstones); err != nil {
		t.Fatalf("query tombstones after erase: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_type = 'ConsultationPatient' AND stream_id = $1`, patientID).Scan(&patientEvents); err != nil {
		t.Fatalf("query patient events after erase: %v", err)
	}
	if directoryStatus != "erased" || followUps != 0 || keys != 0 || tombstones != 1 || patientEvents != 2 {
		t.Fatalf("post-erasure follow-up guard state status=%s followups=%d keys=%d tombstones=%d events=%d, want erased/0/0/1/2",
			directoryStatus, followUps, keys, tombstones, patientEvents)
	}
}
