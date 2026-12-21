//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func TestProtoJSONQueryResponses(t *testing.T) {
	patientID := newID("proto-patient")
	registerPatientOK(t, patientID, "Proto Patient", "+1555333001")
	entryID := newID("proto-entry")
	checkInOK(t, entryID, patientID, "standard", "proto reason")

	patient := getPatientJSON(t, patientID)
	for _, key := range []string{"patient_id", "full_name", "contact_phone", "erased", "registered_at", "updated_at", "erased_at"} {
		if _, ok := patient[key]; !ok {
			t.Fatalf("patient response missing protojson key %q: %+v", key, patient)
		}
	}
	if patient["patient_id"] != patientID || patient["full_name"] != "Proto Patient" || patient["erased"] != false {
		t.Fatalf("unexpected patient response: %+v", patient)
	}

	queueResp := callAPI(t, http.MethodGet, "/v1/queue-entries?patient_id="+patientID, rest.RoleReceptionist, "", "")
	queueBody := expectStatus(t, queueResp, http.StatusOK)
	var queue map[string]any
	if err := json.Unmarshal([]byte(queueBody), &queue); err != nil {
		t.Fatalf("decode queue response %q: %v", queueBody, err)
	}
	entries, ok := queue["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("unexpected queue entries response: %+v", queue)
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		t.Fatalf("unexpected queue entry shape: %+v", entries[0])
	}
	for _, key := range []string{"entry_id", "patient_id", "priority", "status", "room", "reason_code", "checked_in_at", "called_at", "cancelled_at", "marked_at"} {
		if _, exists := entry[key]; !exists {
			t.Fatalf("queue entry missing protojson key %q: %+v", key, entry)
		}
	}
	if entry["entry_id"] != entryID || entry["status"] != "waiting" || entry["priority"] != "standard" {
		t.Fatalf("unexpected queue entry: %+v", entry)
	}

	callQueueEntryOK(t, entryID, "room-9")
	consultationID := "consultation-" + entryID
	waitForConsultationOpened(t, consultationID)
	expectStatus(t, startConsultation(t, "", consultationID, "clinician-7", "bill-proto"), http.StatusNoContent)
	expectStatus(t, recordClinicalNote(t, "", consultationID, "note-1", "proto note"), http.StatusNoContent)

	consultation := getConsultationJSON(t, consultationID)
	for _, key := range []string{
		"consultation_id", "entry_id", "patient_id", "room", "status", "clinician_id",
		"billing_ref", "note_count", "redacted", "opened_at", "started_at", "completed_at", "erased_at",
	} {
		if _, exists := consultation[key]; !exists {
			t.Fatalf("consultation response missing protojson key %q: %+v", key, consultation)
		}
	}
	if consultation["consultation_id"] != consultationID ||
		consultation["status"] != "started" ||
		consultation["billing_ref"] != "bill-proto" ||
		int(consultation["note_count"].(float64)) != 1 ||
		consultation["redacted"] != false {
		t.Fatalf("unexpected consultation response: %+v", consultation)
	}

	listResp := callAPI(t, http.MethodGet, "/v1/consultations?patient_id="+patientID, rest.RoleClinician, "", "")
	listBody := expectStatus(t, listResp, http.StatusOK)
	var listed map[string]any
	if err := json.Unmarshal([]byte(listBody), &listed); err != nil {
		t.Fatalf("decode consultation list %q: %v", listBody, err)
	}
	consultations, ok := listed["consultations"].([]any)
	if !ok || len(consultations) != 1 {
		t.Fatalf("unexpected consultation list response: %+v", listed)
	}
	summary, ok := consultations[0].(map[string]any)
	if !ok {
		t.Fatalf("unexpected consultation summary shape: %+v", consultations[0])
	}
	for _, key := range []string{"consultation_id", "entry_id", "patient_id", "room", "status", "redacted", "opened_at", "completed_at", "erased_at"} {
		if _, exists := summary[key]; !exists {
			t.Fatalf("consultation summary missing protojson key %q: %+v", key, summary)
		}
	}
	if !strings.Contains(listBody, `"consultation_id"`) {
		t.Fatalf("expected snake_case protojson field in %s", listBody)
	}
}
