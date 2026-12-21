//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"
)

func TestDeclaredScenarioFlows(t *testing.T) {
	t.Run("register-patient", func(t *testing.T) {
		patientID := newID("reg")
		expectStatus(t, registerPatient(t, "register-patient", patientID, "Ada Lovelace", "+15550100"), http.StatusNoContent)
		patient := getPatientJSON(t, patientID)
		if patient["full_name"] != "Ada Lovelace" || patient["contact_phone"] != "+15550100" {
			t.Fatalf("unexpected patient directory row: %+v", patient)
		}
	})

	t.Run("register-patient-noop", func(t *testing.T) {
		patientID := newID("reg-noop")
		registerPatientOK(t, patientID, "Grace Hopper", "+15550101")
		expectStatus(t, registerPatient(t, "register-patient-noop", patientID, "Grace Hopper", "+15550101"), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "patient", patientID, 1)
	})

	t.Run("register-patient-rejected", func(t *testing.T) {
		patientID := newID("reg-rej")
		expectStatus(t, registerPatient(t, "register-patient-rejected", patientID, "   ", "+15550102"), http.StatusBadRequest)
		expectStreamEventCount(t, "reception", "patient", patientID, 0)
	})

	t.Run("update-patient-contact", func(t *testing.T) {
		patientID := newID("upd")
		registerPatientOK(t, patientID, "Alan Turing", "+15550103")
		expectStatus(t, updateContact(t, "update-patient-contact", patientID, "+15550104"), http.StatusNoContent)
	})

	t.Run("update-patient-contact-noop", func(t *testing.T) {
		patientID := newID("upd-noop")
		registerPatientOK(t, patientID, "Katherine Johnson", "+15550105")
		expectStatus(t, updateContact(t, "update-patient-contact-noop", patientID, "+15550105"), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "patient", patientID, 1)
	})

	t.Run("update-patient-contact-rejected", func(t *testing.T) {
		missingID := newID("missing")
		expectStatus(t, updateContact(t, "update-patient-contact-rejected", missingID, "+15550106"), http.StatusNotFound)
		expectStreamEventCount(t, "reception", "patient", missingID, 0)
	})

	t.Run("erase-patient", func(t *testing.T) {
		patientID, entryID, consultationID := setupOpenedConsultation(t, "erase")
		expectStatus(t, erasePatient(t, "erase-patient", patientID), http.StatusNoContent)
		waitForTraceNode(t, "erase-patient", "ConsultationPatientErased")
		waitForTraceNode(t, "erase-patient", "consultation_summaries")
		waitForSummaryRedacted(t, consultationID)
		_ = entryID
	})

	t.Run("erase-patient-noop", func(t *testing.T) {
		patientID := newID("erase-noop")
		registerPatientOK(t, patientID, "Erase Once", "+15550107")
		expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)
		expectStatus(t, erasePatient(t, "erase-patient-noop", patientID), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "patient", patientID, 2)
	})

	t.Run("check-in-patient", func(t *testing.T) {
		patientID := newID("chk-patient")
		registerPatientOK(t, patientID, "Check In", "+15550108")
		entryID := newID("chk-entry")
		expectStatus(t, checkInPatient(t, "check-in-patient", entryID, patientID, "standard", "fever"), http.StatusNoContent)
	})

	t.Run("check-in-patient-noop", func(t *testing.T) {
		patientID := newID("chk-noop-patient")
		registerPatientOK(t, patientID, "Check Noop", "+15550109")
		entryID := newID("chk-noop-entry")
		checkInOK(t, entryID, patientID, "urgent", "chest pain")
		expectStatus(t, checkInPatient(t, "check-in-patient-noop", entryID, patientID, "urgent", "chest pain"), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 1)
	})

	t.Run("check-in-patient-rejected", func(t *testing.T) {
		entryID := newID("chk-rej-entry")
		expectStatus(t, checkInPatient(t, "check-in-patient-rejected", entryID, newID("missing-patient"), "standard", "fever"), http.StatusNotFound)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 0)
	})

	t.Run("call-next-patient", func(t *testing.T) {
		patientID := newID("call-patient")
		registerPatientOK(t, patientID, "Call Next", "+15550110")
		entryID := newID("call-entry")
		checkInOK(t, entryID, patientID, "standard", "cough")
		expectStatus(t, callQueueEntry(t, "call-next-patient", entryID, "room-2"), http.StatusNoContent)
		waitForTraceNode(t, "call-next-patient", "ConsultationOpened")
		waitForTraceNode(t, "call-next-patient", "consultation_summaries")
		waitForConsultationOpened(t, "consultation-"+entryID)
	})

	t.Run("call-next-patient-noop", func(t *testing.T) {
		patientID := newID("call-noop-patient")
		registerPatientOK(t, patientID, "Call Noop", "+15550111")
		entryID := newID("call-noop-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		callQueueEntryOK(t, entryID, "room-2")
		expectStatus(t, callQueueEntry(t, "call-next-patient-noop", entryID, "room-2"), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 2)
	})

	t.Run("cancel-queue-entry", func(t *testing.T) {
		patientID := newID("cancel-patient")
		registerPatientOK(t, patientID, "Cancel Entry", "+15550112")
		entryID := newID("cancel-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		expectStatus(t, cancelQueueEntry(t, "cancel-queue-entry", entryID, "patient_left"), http.StatusNoContent)
	})

	t.Run("cancel-queue-entry-noop", func(t *testing.T) {
		patientID := newID("cancel-noop-patient")
		registerPatientOK(t, patientID, "Cancel Noop", "+15550113")
		entryID := newID("cancel-noop-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		expectStatus(t, cancelQueueEntry(t, "", entryID, "patient_left"), http.StatusNoContent)
		expectStatus(t, cancelQueueEntry(t, "cancel-queue-entry-noop", entryID, "patient_left"), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 2)
	})

	t.Run("cancel-queue-entry-rejected", func(t *testing.T) {
		patientID := newID("cancel-rej-patient")
		registerPatientOK(t, patientID, "Cancel Rejected", "+15550114")
		entryID := newID("cancel-rej-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		callQueueEntryOK(t, entryID, "room-3")
		expectStatus(t, cancelQueueEntry(t, "cancel-queue-entry-rejected", entryID, "too_late"), http.StatusConflict)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 2)
	})

	t.Run("mark-no-show", func(t *testing.T) {
		patientID := newID("noshow-patient")
		registerPatientOK(t, patientID, "Mark No Show", "+15550115")
		entryID := newID("noshow-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		expectStatus(t, markNoShow(t, "mark-no-show", entryID), http.StatusNoContent)
	})

	t.Run("mark-no-show-noop", func(t *testing.T) {
		patientID := newID("noshow-noop-patient")
		registerPatientOK(t, patientID, "No Show Noop", "+15550116")
		entryID := newID("noshow-noop-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		expectStatus(t, markNoShow(t, "", entryID), http.StatusNoContent)
		expectStatus(t, markNoShow(t, "mark-no-show-noop", entryID), http.StatusNoContent)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 2)
	})

	t.Run("mark-no-show-rejected", func(t *testing.T) {
		patientID := newID("noshow-rej-patient")
		registerPatientOK(t, patientID, "No Show Rejected", "+15550117")
		entryID := newID("noshow-rej-entry")
		checkInOK(t, entryID, patientID, "standard", "checkup")
		expectStatus(t, cancelQueueEntry(t, "", entryID, "patient_left"), http.StatusNoContent)
		expectStatus(t, markNoShow(t, "mark-no-show-rejected", entryID), http.StatusConflict)
		expectStreamEventCount(t, "reception", "queue_entry", entryID, 2)
	})

	t.Run("start-consultation", func(t *testing.T) {
		_, _, consultationID := setupOpenedConsultation(t, "start")
		expectStatus(t, startConsultation(t, "start-consultation", consultationID, "clinician-1", "bill-001"), http.StatusNoContent)
	})

	t.Run("start-consultation-noop", func(t *testing.T) {
		_, _, consultationID := setupOpenedConsultation(t, "start-noop")
		expectStatus(t, startConsultation(t, "", consultationID, "clinician-1", "bill-001"), http.StatusNoContent)
		expectStatus(t, startConsultation(t, "start-consultation-noop", consultationID, "clinician-1", "bill-001"), http.StatusNoContent)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 2)
	})

	t.Run("start-consultation-rejected", func(t *testing.T) {
		consultationID := newID("consultation-missing")
		expectStatus(t, startConsultation(t, "start-consultation-rejected", consultationID, "clinician-1", "bill-001"), http.StatusNotFound)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 0)
	})

	t.Run("record-clinical-note", func(t *testing.T) {
		_, _, consultationID := setupOpenedConsultation(t, "note")
		expectStatus(t, recordClinicalNote(t, "record-clinical-note", consultationID, "note-1", "stable patient"), http.StatusNoContent)
	})

	t.Run("record-clinical-note-noop", func(t *testing.T) {
		_, _, consultationID := setupOpenedConsultation(t, "note-noop")
		expectStatus(t, recordClinicalNote(t, "", consultationID, "note-1", "stable patient"), http.StatusNoContent)
		expectStatus(t, recordClinicalNote(t, "record-clinical-note-noop", consultationID, "note-1", "stable patient"), http.StatusNoContent)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 2)
	})

	t.Run("record-clinical-note-rejected", func(t *testing.T) {
		consultationID := newID("consultation-missing")
		expectStatus(t, recordClinicalNote(t, "record-clinical-note-rejected", consultationID, "note-1", "stable"), http.StatusNotFound)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 0)
	})

	t.Run("complete-consultation", func(t *testing.T) {
		_, _, consultationID := setupOpenedConsultation(t, "complete")
		expectStatus(t, startConsultation(t, "", consultationID, "clinician-1", "bill-002"), http.StatusNoContent)
		expectStatus(t, completeConsultation(t, "complete-consultation", consultationID, "recovered"), http.StatusNoContent)
	})

	t.Run("complete-consultation-noop", func(t *testing.T) {
		_, _, consultationID := setupOpenedConsultation(t, "complete-noop")
		expectStatus(t, completeConsultation(t, "", consultationID, "recovered"), http.StatusNoContent)
		expectStatus(t, completeConsultation(t, "complete-consultation-noop", consultationID, "recovered"), http.StatusNoContent)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 2)
	})

	t.Run("complete-consultation-rejected", func(t *testing.T) {
		consultationID := newID("consultation-missing")
		expectStatus(t, completeConsultation(t, "complete-consultation-rejected", consultationID, "recovered"), http.StatusNotFound)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 0)
	})

	t.Run("patient-visit", func(t *testing.T) {
		patientID := newID("journey")
		entryID := newID("journey-entry")
		expectStatus(t, registerPatient(t, "patient-visit", patientID, "Journey Patient", "+15550118"), http.StatusNoContent)
		checkInOK(t, entryID, patientID, "urgent", "follow-up")
		callQueueEntryOK(t, entryID, "room-4")
		consultationID := "consultation-" + entryID
		openElapsed := waitForConsultationOpenedWithin(t, consultationID, 2*time.Second)
		if openElapsed > 2*time.Second {
			t.Fatalf("consultation opened in %s, exceeding 2s SLA", openElapsed)
		}
		expectStatus(t, startConsultation(t, "", consultationID, "clinician-2", "bill-journey"), http.StatusNoContent)
		expectStatus(t, recordClinicalNote(t, "", consultationID, "journey-note", "follow up in a week"), http.StatusNoContent)
		expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)
		redactElapsed := waitForSummaryRedactedWithin(t, consultationID, 2*time.Second)
		if redactElapsed > 2*time.Second {
			t.Fatalf("consultation redacted in %s, exceeding 2s SLA", redactElapsed)
		}
		patient := getPatientJSON(t, patientID)
		if patient["erased"] != true || patient["full_name"] != "" || patient["contact_phone"] != "" {
			t.Fatalf("expected erased patient directory, got %+v", patient)
		}
	})
}
