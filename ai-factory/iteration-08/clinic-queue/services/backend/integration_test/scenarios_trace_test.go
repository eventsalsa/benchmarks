//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"eventsalsa.dev/choreo"
)

func TestChoreoScenariosExport(t *testing.T) {
	rt := newTestRuntime(t)

	runScenarioPatientQueueHappy(t, rt)
	runScenarioPatientContactAndCancel(t, rt)
	runScenarioPatientErasure(t, rt)
	runScenarioKioskTokenLifecycle(t, rt)
	runScenarioDuplicateRegistrationNoop(t, rt)
	runScenarioConsultationHappy(t, rt)
	runScenarioConsultationErasure(t, rt)
	runScenarioFollowUpDuplicateNoop(t, rt)
	runScenarioReceptionToConsultationJourney(t, rt)

	_ = rt.compileAndVerifySnapshot()

	outPath := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT"))
	if outPath == "" {
		return
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create trace output dir: %v", err)
		}
	}
	if err := rt.rec.WriteSnapshotOrRaw(outPath); err != nil {
		t.Fatalf("write choreography trace snapshot: %v", err)
	}
	t.Logf("exported choreography trace to %s", outPath)
}

func runScenarioPatientQueueHappy(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "patient-queue-happy"
	const patientID = "pat-queue-happy"
	const queueEntryID = "qe-queue-happy"

	rt.scenarioRequest(flowKey, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Ada Lovelace","contact_info":"Ada@Example.com"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Ada Lovelace","reason":"Fever"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 1","display_name":"Ada Lovelace"}`, patientID),
		http.StatusNoContent)

	rt.waitForTrace("PatientCalledInbound async chain", func(nodes []choreo.RawNode) bool {
		return hasTracedNodeOutcome(nodes, flowKey, choreo.KindPolicy, "PatientCalledInbound", choreo.OutcomeSucceeded) &&
			hasTracedNode(nodes, flowKey, choreo.KindCommand, "StartConsultation") &&
			hasTracedNode(nodes, flowKey, choreo.KindEvent, "ConsultationStarted") &&
			hasTracedNode(nodes, flowKey, choreo.KindProjection, "consultation_directory")
	})
}

func runScenarioPatientContactAndCancel(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "patient-contact-and-cancel"
	const patientID = "pat-contact-cancel"
	const queueEntryID = "qe-contact-cancel"

	rt.scenarioRequest(flowKey, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Grace Hopper","contact_info":"grace@example.com"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPatch, "/patients/"+patientID+"/contact", tokenReceptionist,
		`{"contact_info":"grace.hopper@example.com"}`,
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Grace Hopper","reason":"Checkup"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/cancel", tokenReceptionist,
		"", http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Grace Hopper","reason":"Checkup"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/no-show", tokenReceptionist,
		"", http.StatusNoContent)
}

func runScenarioPatientErasure(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "patient-erasure"
	const patientID = "pat-erasure"

	rt.scenarioRequest(flowKey, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Erased Patient","contact_info":"erased@example.com"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodDelete, "/patients/"+patientID, tokenAdmin,
		"", http.StatusNoContent)

	rt.waitForTrace("PatientErasedInbound async chain", func(nodes []choreo.RawNode) bool {
		return hasTracedNodeOutcome(nodes, flowKey, choreo.KindPolicy, "PatientErasedInbound", choreo.OutcomeSucceeded) &&
			hasTracedNode(nodes, flowKey, choreo.KindCommand, "ErasePatientRecords") &&
			hasTracedNode(nodes, flowKey, choreo.KindEvent, "PatientRecordsErased") &&
			hasTracedNode(nodes, flowKey, choreo.KindProjection, "consultation_directory")
	})
}

func runScenarioKioskTokenLifecycle(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "kiosk-token-lifecycle"
	const kioskID = "kiosk-lifecycle"

	rt.scenarioRequest(flowKey, http.MethodPost, "/kiosk-tokens/"+kioskID, tokenAdmin,
		`{"token":"kiosk-token-1"}`, http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/kiosk-tokens/"+kioskID+"/rotate", tokenAdmin,
		`{"token":"kiosk-token-2"}`, http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodDelete, "/kiosk-tokens/"+kioskID, tokenAdmin,
		"", http.StatusNoContent)
}

func runScenarioDuplicateRegistrationNoop(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "duplicate-registration-noop"
	const patientID = "pat-duplicate-noop"
	body := fmt.Sprintf(`{"patient_id":%q,"full_name":"Duplicate Patient","contact_info":"dup@example.com"}`, patientID)

	rt.scenarioRequest(flowKey, http.MethodPost, "/patients", tokenReceptionist, body, http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/patients", tokenReceptionist, body, http.StatusNoContent)
	if count := rt.queryInt(`SELECT COUNT(*) FROM reception.events WHERE stream_type = 'patient' AND stream_id = $1`, patientID); count != 1 {
		t.Fatalf("duplicate registration emitted events: count=%d", count)
	}
}

func runScenarioConsultationHappy(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "consultation-happy"
	const consultationID = "cons-happy"
	const patientID = "cons-pat-happy"
	const followUpID = "fu-happy"

	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations", tokenClinician,
		fmt.Sprintf(`{"consultation_id":%q,"patient_id":%q,"room":"Room 3","patient_display_name":"Marie Curie"}`, consultationID, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations/"+consultationID+"/notes", tokenClinician,
		fmt.Sprintf(`{"patient_id":%q,"note_text":"Normal examination"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations/"+consultationID+"/complete", tokenClinician,
		"", http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/follow-ups", tokenClinician,
		fmt.Sprintf(`{"follow_up_id":%q,"patient_id":%q,"consultation_id":%q,"reason":"Review recovery","scheduled_for":"2026-06-20T09:00:00Z"}`, followUpID, patientID, consultationID),
		http.StatusCreated)
}

func runScenarioConsultationErasure(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "consultation-erasure"
	const patientID = "cons-pat-erasure"
	const consultationID = "cons-erasure"

	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations", tokenClinician,
		fmt.Sprintf(`{"consultation_id":%q,"patient_id":%q,"room":"Room 4","patient_display_name":"Erasure Target"}`, consultationID, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodDelete, "/consultations/patients/"+patientID, tokenAdmin,
		"", http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/follow-ups", tokenClinician,
		fmt.Sprintf(`{"follow_up_id":"fu-after-erasure","patient_id":%q,"consultation_id":%q,"reason":"Should reject","scheduled_for":"2026-06-20T09:00:00Z"}`, patientID, consultationID),
		http.StatusGone)
}

func runScenarioFollowUpDuplicateNoop(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "follow-up-duplicate-noop"
	const consultationID = "cons-follow-up-noop"
	const patientID = "cons-pat-follow-up-noop"
	const followUpID = "fu-duplicate-noop"
	body := fmt.Sprintf(`{"follow_up_id":%q,"patient_id":%q,"consultation_id":%q,"reason":"Duplicate check","scheduled_for":"2026-06-21T10:00:00Z"}`, followUpID, patientID, consultationID)

	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations", tokenClinician,
		fmt.Sprintf(`{"consultation_id":%q,"patient_id":%q,"room":"Room 5","patient_display_name":"Follow Up Patient"}`, consultationID, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/follow-ups", tokenClinician, body, http.StatusCreated)
	rt.scenarioRequest(flowKey, http.MethodPost, "/follow-ups", tokenClinician, body, http.StatusCreated)
}

func runScenarioReceptionToConsultationJourney(t *testing.T, rt *testRuntime) {
	t.Helper()
	const flowKey = "reception-to-consultation-journey"
	const patientID = "pat-journey"
	const queueEntryID = "qe-journey"

	rt.scenarioRequest(flowKey, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Alan Turing","contact_info":"alan@example.com"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Alan Turing","reason":"Consultation"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 2","display_name":"Alan Turing"}`, patientID),
		http.StatusNoContent)

	rt.waitForTrace("journey PatientCalledInbound async chain", func(nodes []choreo.RawNode) bool {
		return hasTracedNodeOutcome(nodes, flowKey, choreo.KindPolicy, "PatientCalledInbound", choreo.OutcomeSucceeded) &&
			hasTracedNode(nodes, flowKey, choreo.KindCommand, "StartConsultation") &&
			hasTracedNode(nodes, flowKey, choreo.KindEvent, "ConsultationStarted") &&
			hasTracedNode(nodes, flowKey, choreo.KindProjection, "consultation_directory")
	})
	rt.waitFor("journey consultation projection row", func() (bool, error) {
		var count int
		err := rt.pool.QueryRow(
			context.Background(),
			`SELECT COUNT(*) FROM consultation.consultations WHERE consultation_id = $1`,
			queueEntryID,
		).Scan(&count)
		return count == 1, err
	})

	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations/"+queueEntryID+"/notes", tokenClinician,
		fmt.Sprintf(`{"patient_id":%q,"note_text":"Journey note"}`, patientID),
		http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/consultations/"+queueEntryID+"/complete", tokenClinician,
		"", http.StatusNoContent)
	rt.scenarioRequest(flowKey, http.MethodPost, "/follow-ups", tokenClinician,
		fmt.Sprintf(`{"follow_up_id":"fu-journey","patient_id":%q,"consultation_id":%q,"reason":"Journey follow-up","scheduled_for":"2026-06-22T11:00:00Z"}`, patientID, queueEntryID),
		http.StatusCreated)
}
