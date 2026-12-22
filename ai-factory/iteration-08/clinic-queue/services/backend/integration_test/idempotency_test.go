//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"uuid"
)

func TestIdempotentDuplicatesEmitZeroEvents(t *testing.T) {
	rt := newTestRuntime(t)
	patientID := "pat-" + uuid.New().String()
	queueEntryID := "qe-" + uuid.New().String()
	secondQueueEntryID := "qe-" + uuid.New().String()

	registerBody := fmt.Sprintf(
		`{"patient_id":%q,"full_name":"Idempotent Patient","contact_info":"idempotent@example.com"}`,
		patientID,
	)
	rt.mustRequest(context.Background(), http.MethodPost, "/patients", tokenReceptionist, registerBody, http.StatusNoContent)
	if count := receptionEventCount(rt, "patient", patientID); count != 1 {
		t.Fatalf("PatientRegistered event count = %d, want 1", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/patients", tokenReceptionist, registerBody, http.StatusNoContent)
	if count := receptionEventCount(rt, "patient", patientID); count != 1 {
		t.Fatalf("duplicate RegisterPatient emitted events: count=%d", count)
	}

	checkInBody := fmt.Sprintf(`{"patient_id":%q,"display_name":"Idempotent Patient","reason":"Checkup"}`, patientID)
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist, checkInBody, http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", queueEntryID); count != 1 {
		t.Fatalf("PatientCheckedIn event count = %d, want 1", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist, checkInBody, http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", queueEntryID); count != 1 {
		t.Fatalf("duplicate CheckInPatient emitted events: count=%d", count)
	}

	callBody := fmt.Sprintf(`{"patient_id":%q,"room":"Room 1","display_name":"Idempotent Patient"}`, patientID)
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist, callBody, http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", queueEntryID); count != 2 {
		t.Fatalf("PatientCalled event count = %d, want 2", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist, callBody, http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", queueEntryID); count != 2 {
		t.Fatalf("duplicate CallNextPatient emitted events: count=%d", count)
	}

	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/cancel", tokenReceptionist, "", http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", queueEntryID); count != 3 {
		t.Fatalf("CheckInCancelled event count = %d, want 3", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/cancel", tokenReceptionist, "", http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", queueEntryID); count != 3 {
		t.Fatalf("duplicate CancelCheckIn emitted events: count=%d", count)
	}

	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+secondQueueEntryID+"/check-in", tokenReceptionist, checkInBody, http.StatusNoContent)
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+secondQueueEntryID+"/no-show", tokenReceptionist, "", http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", secondQueueEntryID); count != 2 {
		t.Fatalf("PatientMarkedNoShow event count = %d, want 2", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+secondQueueEntryID+"/no-show", tokenReceptionist, "", http.StatusNoContent)
	if count := receptionEventCount(rt, "queue_entry", secondQueueEntryID); count != 2 {
		t.Fatalf("duplicate MarkNoShow emitted events: count=%d", count)
	}

	consultationID := "cons-" + uuid.New().String()
	consultationPatientID := "cpat-" + uuid.New().String()
	startBody := fmt.Sprintf(
		`{"consultation_id":%q,"patient_id":%q,"room":"Room 2","patient_display_name":"Consulted Patient"}`,
		consultationID,
		consultationPatientID,
	)
	rt.mustRequest(context.Background(), http.MethodPost, "/consultations", tokenClinician, startBody, http.StatusNoContent)
	if count := consultationEventCount(rt, "consultation", consultationID); count != 1 {
		t.Fatalf("ConsultationStarted event count = %d, want 1", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/consultations", tokenClinician, startBody, http.StatusNoContent)
	if count := consultationEventCount(rt, "consultation", consultationID); count != 1 {
		t.Fatalf("duplicate StartConsultation emitted events: count=%d", count)
	}

	noteBody := fmt.Sprintf(`{"patient_id":%q,"note_text":"Idempotent note"}`, consultationPatientID)
	rt.mustRequest(context.Background(), http.MethodPost, "/consultations/"+consultationID+"/notes", tokenClinician, noteBody, http.StatusNoContent)
	rt.mustRequest(context.Background(), http.MethodPost, "/consultations/"+consultationID+"/complete", tokenClinician, "", http.StatusNoContent)
	if count := consultationEventCount(rt, "consultation", consultationID); count != 3 {
		t.Fatalf("consultation event count = %d, want 3", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/consultations/"+consultationID+"/complete", tokenClinician, "", http.StatusNoContent)
	if count := consultationEventCount(rt, "consultation", consultationID); count != 3 {
		t.Fatalf("duplicate CompleteConsultation emitted events: count=%d", count)
	}
	rt.mustRequest(context.Background(), http.MethodPost, "/consultations/"+consultationID+"/notes", tokenClinician, noteBody, http.StatusConflict)

	erasurePatientID := "pat-" + uuid.New().String()
	eraseRegisterBody := fmt.Sprintf(
		`{"patient_id":%q,"full_name":"Erase Me","contact_info":"erase@example.com"}`,
		erasurePatientID,
	)
	rt.mustRequest(context.Background(), http.MethodPost, "/patients", tokenReceptionist, eraseRegisterBody, http.StatusNoContent)
	rt.mustRequest(context.Background(), http.MethodDelete, "/patients/"+erasurePatientID, tokenAdmin, "", http.StatusNoContent)
	if count := receptionEventCount(rt, "patient", erasurePatientID); count != 2 {
		t.Fatalf("PatientErased event count = %d, want 2", count)
	}
	rt.mustRequest(context.Background(), http.MethodDelete, "/patients/"+erasurePatientID, tokenAdmin, "", http.StatusNoContent)
	if count := receptionEventCount(rt, "patient", erasurePatientID); count != 2 {
		t.Fatalf("duplicate ErasePatient emitted events: count=%d", count)
	}

	consultationErasurePatientID := "cpat-" + uuid.New().String()
	rt.mustRequest(context.Background(), http.MethodDelete, "/consultations/patients/"+consultationErasurePatientID, tokenAdmin, "", http.StatusNoContent)
	erasureStreamID := "erasure:" + consultationErasurePatientID
	if count := consultationEventCount(rt, "consultation", erasureStreamID); count != 1 {
		t.Fatalf("PatientRecordsErased event count = %d, want 1", count)
	}
	rt.mustRequest(context.Background(), http.MethodDelete, "/consultations/patients/"+consultationErasurePatientID, tokenAdmin, "", http.StatusNoContent)
	if count := consultationEventCount(rt, "consultation", erasureStreamID); count != 1 {
		t.Fatalf("duplicate ErasePatientRecords emitted events: count=%d", count)
	}
}

func receptionEventCount(rt *testRuntime, streamType, streamID string) int {
	rt.t.Helper()
	return rt.queryInt(
		`SELECT COUNT(*) FROM reception.events WHERE stream_type = $1 AND stream_id = $2`,
		streamType,
		streamID,
	)
}

func consultationEventCount(rt *testRuntime, streamType, streamID string) int {
	rt.t.Helper()
	return rt.queryInt(
		`SELECT COUNT(*) FROM consultation.events WHERE stream_type = $1 AND stream_id = $2`,
		streamType,
		streamID,
	)
}
