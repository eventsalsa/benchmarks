//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/encryption"

	consultationevents "clinic-queue/backend/internal/component/consultation/domain/events/v1"
	consultationpersistence "clinic-queue/backend/internal/component/consultation/infra/persistence"
	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

func setupCalledConsultation(t *testing.T, rt *testRuntime, prefix string) (string, string) {
	t.Helper()
	ctx := context.Background()
	patientID := prefix + "-pat-" + uuid.New().String()
	queueEntryID := "qe-" + uuid.New().String()
	consultationID := queueEntryID

	rt.mustRequest(ctx, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Follow Up Patient","contact_info":"follow.up@example.com"}`, patientID),
		http.StatusNoContent)
	rt.mustRequest(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Follow Up Patient","reason":"Consultation"}`, patientID),
		http.StatusNoContent)
	rt.mustRequest(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 9","display_name":"Follow Up Patient"}`, patientID),
		http.StatusNoContent)
	rt.waitFor("consultation started by PatientCalledV1", func() (bool, error) {
		return rt.queryInt(
			`SELECT COUNT(*) FROM consultation.consultations WHERE consultation_id = $1 AND patient_id = $2`,
			consultationID, patientID,
		) == 1, nil
	})
	return patientID, consultationID
}

func scheduleFollowUpBody(followUpID, patientID, consultationID, reason string, scheduledFor time.Time) string {
	return fmt.Sprintf(
		`{"follow_up_id":%q,"patient_id":%q,"consultation_id":%q,"reason":%q,"scheduled_for":%q}`,
		followUpID, patientID, consultationID, reason, scheduledFor.Format(time.RFC3339),
	)
}

func assertFollowUpErrorResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, wantStatus, rec.Body.String())
	}
	var decoded ogenapi.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode error response: %v; body=%s", err, rec.Body.String())
	}
	if decoded.Code != wantCode {
		t.Fatalf("error code = %q, want %q; body=%s", decoded.Code, wantCode, rec.Body.String())
	}
}

func assertFollowUpEventsZeroRedacted(t *testing.T, rt *testRuntime, followUpID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := rt.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin replay tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	stream, err := rt.consultationEventStore.ReadStream(ctx, tx, "follow_up", followUpID, nil, nil)
	if err != nil {
		t.Fatalf("read follow_up stream: %v", err)
	}
	events, err := rt.consultationEventCodec.Decode(ctx, tx, stream.Events)
	if err != nil {
		t.Fatalf("decode follow_up stream: %v", err)
	}
	found := false
	for _, event := range events {
		if ev, ok := event.(consultationevents.FollowUpScheduled); ok {
			found = true
			if ev.Reason != "" {
				t.Fatalf("replayed FollowUpScheduled leaked PII: %+v", ev)
			}
		}
	}
	if !found {
		t.Fatalf("expected FollowUpScheduled event in follow_up/%s", followUpID)
	}
}

func waitForConsultationErasureFanOut(t *testing.T, rt *testRuntime, patientID string) {
	t.Helper()
	ctx := context.Background()
	rt.waitFor("consultation erasure fan-out", func() (bool, error) {
		destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, consultationpersistence.PatientKeyScope, patientID)
		if err != nil {
			return false, err
		}
		if !destroyed {
			return false, nil
		}
		return rt.queryInt(
			`SELECT COUNT(*) FROM consultation.events WHERE stream_type = 'consultation' AND stream_id = $1 AND event_type = 'PatientRecordsErased'`,
			"erasure:"+patientID,
		) == 1, nil
	})
}

func TestScheduleFollowUpHappyPath(t *testing.T) {
	rt := newTestRuntime(t)
	ctx := context.Background()
	patientID, consultationID := setupCalledConsultation(t, rt, "follow-up-happy")
	followUpID := "fu-" + uuid.New().String()
	scheduledFor := time.Date(2026, 12, 30, 9, 30, 0, 0, time.UTC)
	reason := "Review lab results in two weeks"

	rt.mustRequest(ctx, http.MethodPost, "/follow-ups", tokenClinician,
		scheduleFollowUpBody(followUpID, patientID, consultationID, reason, scheduledFor),
		http.StatusCreated)

	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.events WHERE stream_type = 'follow_up' AND stream_id = $1 AND event_type = 'FollowUpScheduled'`,
		followUpID,
	); got != 1 {
		t.Fatalf("follow_up event count = %d, want 1", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.follow_ups WHERE follow_up_id = $1 AND patient_id = $2 AND consultation_id = $3 AND status = 'scheduled' AND reason_cipher <> '' AND reason_cipher <> $4`,
		followUpID, patientID, consultationID, reason,
	); got != 1 {
		t.Fatalf("follow_ups row not populated with encrypted reason")
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.snapshots WHERE stream_type = 'follow_up' AND stream_id = $1`,
		followUpID,
	); got != 1 {
		t.Fatalf("follow_up snapshot count = %d, want 1", got)
	}

	rec := rt.mustRequest(ctx, http.MethodGet, "/follow-ups/"+followUpID, tokenClinician, "", http.StatusOK)
	var got ogenapi.FollowUp
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode follow-up response: %v; body=%s", err, rec.Body.String())
	}
	if got.FollowUpID != followUpID || got.PatientID != patientID || got.ConsultationID != consultationID {
		t.Fatalf("unexpected follow-up identity: %+v", got)
	}
	if got.Reason != reason {
		t.Fatalf("follow-up reason = %q, want %q", got.Reason, reason)
	}
	if !got.ScheduledFor.Equal(scheduledFor) {
		t.Fatalf("scheduled_for = %s, want %s", got.ScheduledFor, scheduledFor)
	}
	if got.ScheduledAt.IsZero() {
		t.Fatalf("scheduled_at must be populated")
	}
	if got.Status != "scheduled" {
		t.Fatalf("status = %q, want scheduled", got.Status)
	}
}

func TestScheduleFollowUpDuplicateIsNoop(t *testing.T) {
	rt := newTestRuntime(t)
	ctx := context.Background()
	patientID, consultationID := setupCalledConsultation(t, rt, "follow-up-dup")
	followUpID := "fu-" + uuid.New().String()
	scheduledFor := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	body := scheduleFollowUpBody(followUpID, patientID, consultationID, "Duplicate follow-up", scheduledFor)

	rt.mustRequest(ctx, http.MethodPost, "/follow-ups", tokenClinician, body, http.StatusCreated)
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.events WHERE stream_type = 'follow_up' AND stream_id = $1`,
		followUpID,
	); got != 1 {
		t.Fatalf("follow_up event count after first schedule = %d, want 1", got)
	}

	rt.mustRequest(ctx, http.MethodPost, "/follow-ups", tokenClinician, body, http.StatusCreated)
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.events WHERE stream_type = 'follow_up' AND stream_id = $1`,
		followUpID,
	); got != 1 {
		t.Fatalf("duplicate ScheduleFollowUp emitted events: count=%d, want 1", got)
	}
}

func TestScheduleFollowUpMissingPatientKeyReturnsNotFound(t *testing.T) {
	rt := newTestRuntime(t)
	ctx := context.Background()
	patientID := "follow-up-missing-pat-" + uuid.New().String()
	consultationID := "cons-" + uuid.New().String()
	followUpID := "fu-" + uuid.New().String()
	scheduledFor := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)

	rec := rt.request(ctx, http.MethodPost, "/follow-ups", tokenClinician,
		scheduleFollowUpBody(followUpID, patientID, consultationID, "No key patient", scheduledFor))
	assertFollowUpErrorResponse(t, rec, http.StatusNotFound, "not_found")

	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = $1 AND scope_id = $2`,
		consultationpersistence.PatientKeyScope, patientID,
	); got != 0 {
		t.Fatalf("ScheduleFollowUp created %d patient key(s), want 0", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.events WHERE stream_type = 'follow_up' AND stream_id = $1`,
		followUpID,
	); got != 0 {
		t.Fatalf("missing-key ScheduleFollowUp emitted %d event(s), want 0", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.follow_ups WHERE follow_up_id = $1`,
		followUpID,
	); got != 0 {
		t.Fatalf("missing-key ScheduleFollowUp created %d follow-up row(s), want 0", got)
	}
}

func TestScheduleFollowUpErasedPatientRedactsAndReturnsGone(t *testing.T) {
	rt := newTestRuntime(t)
	ctx := context.Background()
	patientID, consultationID := setupCalledConsultation(t, rt, "follow-up-erased")
	followUpID := "fu-" + uuid.New().String()
	scheduledFor := time.Date(2027, 1, 5, 11, 0, 0, 0, time.UTC)
	reason := "Sensitive follow-up reason"

	rt.mustRequest(ctx, http.MethodPost, "/follow-ups", tokenClinician,
		scheduleFollowUpBody(followUpID, patientID, consultationID, reason, scheduledFor),
		http.StatusCreated)
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.snapshots WHERE stream_type = 'follow_up' AND stream_id = $1`,
		followUpID,
	); got != 1 {
		t.Fatalf("follow_up snapshot count before erasure = %d, want 1", got)
	}

	rt.mustRequest(ctx, http.MethodDelete, "/patients/"+patientID, tokenAdmin, "", http.StatusNoContent)
	waitForConsultationErasureFanOut(t, rt, patientID)
	rt.waitFor("follow_ups row scrubbed by follow-up erase projection", func() (bool, error) {
		return rt.queryInt(`
			SELECT COUNT(*) FROM consultation.follow_ups
			WHERE follow_up_id = $1 AND patient_id = $2
			  AND status = 'erased' AND reason_cipher = ''`,
			followUpID, patientID,
		) == 1, nil
	})

	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.snapshots WHERE stream_type = 'follow_up' AND stream_id = $1`,
		followUpID,
	); got != 0 {
		t.Fatalf("follow_up snapshot count after erasure = %d, want 0", got)
	}

	assertFollowUpEventsZeroRedacted(t, rt, followUpID)

	rec := rt.mustRequest(ctx, http.MethodGet, "/follow-ups/"+followUpID, tokenClinician, "", http.StatusOK)
	var got ogenapi.FollowUp
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode follow-up response: %v; body=%s", err, rec.Body.String())
	}
	if got.Reason != "" {
		t.Fatalf("GET /follow-ups/%s after erasure returned reason %q, want empty", followUpID, got.Reason)
	}
	if got.Status != "erased" {
		t.Fatalf("status = %q, want erased", got.Status)
	}

	newFollowUpID := "fu-" + uuid.New().String()
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/follow-ups", tokenClinician,
		scheduleFollowUpBody(newFollowUpID, patientID, consultationID, "After erasure", scheduledFor)))

	err := rt.commandBus.Dispatch(ctx, consultationcommands.ScheduleFollowUp{
		FollowUpID:     newFollowUpID,
		PatientID:      patientID,
		ConsultationID: consultationID,
		Reason:         "After erasure direct dispatch",
		ScheduledFor:   scheduledFor,
		ScheduledAt:    time.Now().UTC(),
	})
	if !errors.Is(err, encryption.ErrKeyDestroyed) {
		t.Fatalf("ScheduleFollowUp after erasure error = %v, want encryption.ErrKeyDestroyed", err)
	}
}

func TestScheduleFollowUpAlreadyScheduledAfterErasureReturnsGone(t *testing.T) {
	rt := newTestRuntime(t)
	ctx := context.Background()
	patientID, consultationID := setupCalledConsultation(t, rt, "follow-up-resched-erased")
	followUpID := "fu-" + uuid.New().String()
	scheduledFor := time.Date(2027, 1, 6, 12, 0, 0, 0, time.UTC)
	body := scheduleFollowUpBody(followUpID, patientID, consultationID, "Reschedule after erasure", scheduledFor)

	rt.mustRequest(ctx, http.MethodPost, "/follow-ups", tokenClinician, body, http.StatusCreated)

	rt.mustRequest(ctx, http.MethodDelete, "/patients/"+patientID, tokenAdmin, "", http.StatusNoContent)
	waitForConsultationErasureFanOut(t, rt, patientID)
	rt.waitFor("follow_ups row scrubbed after erasure", func() (bool, error) {
		return rt.queryInt(
			`SELECT COUNT(*) FROM consultation.follow_ups WHERE follow_up_id = $1 AND status = 'erased'`,
			followUpID,
		) == 1, nil
	})

	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/follow-ups", tokenClinician, body))
}
