//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinicqueue.dev/backend/internal/bootstrap"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func TestConsultationOutOfOrderErasureAndLateRegistration(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	patientID := unique("out-of-order")
	erasureEventID := uuid.NewString()
	publishRawContract(t, env, events.PatientErasedTopic, events.PatientErasedType, erasureEventID, erasedContractPayload(t, patientID, time.Now().UTC()))
	waitForConsultationPatient(env, patientID, "erased")

	lateRegistrationEventID := uuid.NewString()
	latePayload := sealedRegistrationContractPayload(t, env.cfg, lateRegistrationEventID, patientID, "Late Patient", "1990-01-01", patientID+"@example.com", "555")
	publishRawContract(t, env, events.PatientRegisteredTopic, events.PatientRegisteredType, lateRegistrationEventID, latePayload)
	time.Sleep(100 * time.Millisecond)

	var eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_id = $1`, patientID).Scan(&eventCount); err != nil {
		t.Fatalf("count consultation patient events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("late registration created events: count=%d, want 1", eventCount)
	}
	var statusCount, tombstoneCount, keyCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.consultation_patient_directory WHERE patient_id = $1 AND status = 'erased'`, patientID).Scan(&statusCount); err != nil {
		t.Fatalf("query directory: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys_tombstones WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&tombstoneCount); err != nil {
		t.Fatalf("query tombstones: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&keyCount); err != nil {
		t.Fatalf("query keys: %v", err)
	}
	if statusCount != 1 || tombstoneCount != 1 || keyCount != 0 {
		t.Fatalf("out-of-order state directory=%d tombstones=%d keys=%d, want 1/1/0", statusCount, tombstoneCount, keyCount)
	}
	var profile struct {
		Status   string `json:"status"`
		FullName string `json:"fullName"`
	}
	env.mustJSON(http.MethodGet, "/consultation-patients/"+patientID, clinicianToken, nil, nil, http.StatusOK, &profile)
	if profile.Status != "erased" || profile.FullName != "" {
		t.Fatalf("late registration resurrected profile: %+v", profile)
	}
	status, _ := env.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": unique("late-consult"), "patientId": patientID, "clinicianId": "clinician-1", "notes": "notes", "diagnosis": "diagnosis",
	}, nil)
	if status != http.StatusGone {
		t.Fatalf("record consultation for erased patient status = %d, want 410", status)
	}

	publishRawContract(t, env, events.PatientErasedTopic, events.PatientErasedType, uuid.NewString(), erasedContractPayload(t, patientID, time.Now().UTC()))
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_id = $1`, patientID).Scan(&eventCount); err != nil {
		t.Fatalf("count consultation patient events after duplicate erase: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("duplicate erasure appended event: count=%d, want 1", eventCount)
	}
}
