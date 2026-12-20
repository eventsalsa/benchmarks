//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestWalkInCareJourney(t *testing.T) {
	ticketID := newID(t, "ticket-journey")
	patientID := newID(t, "patient-journey")
	flowKey := "walk-in-care"

	checkIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "Katherine Johnson",
			"contact_phone": "+1-555-0104",
			"complaint":     "Chest pain",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:    "Receptionist",
		actor:   "receptionist-1",
		flowKey: flowKey,
	})
	if checkIn.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
	}

	assess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body: map[string]any{
			"priority":        "urgent",
			"heart_rate_bpm":  118,
			"temperature_c10": 386,
			"assessed_by":     "nurse-1",
			"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:    "Nurse",
		actor:   "nurse-1",
		flowKey: flowKey,
	})
	if assess.Code != http.StatusOK {
		t.Fatalf("assess status = %d, want 200, body = %s", assess.Code, assess.Body.String())
	}

	waitForConsultationStatus(t, ticketID, "started")

	complete := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + ticketID + "/complete",
		body: map[string]any{
			"physician_id": "physician-1",
			"disposition":  "discharged",
			"completed_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:    "Physician",
		actor:   "physician-1",
		flowKey: flowKey,
	})
	if complete.Code != http.StatusOK {
		t.Fatalf("complete status = %d, want 200, body = %s", complete.Code, complete.Body.String())
	}

	getCompleted := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/consultations/" + ticketID,
		role:   "Physician",
		actor:  "physician-1",
	})
	if getCompleted.Code != http.StatusOK {
		t.Fatalf("get completed consultation status = %d, want 200, body = %s", getCompleted.Code, getCompleted.Body.String())
	}
	var completed map[string]any
	if err := json.Unmarshal(getCompleted.Body.Bytes(), &completed); err != nil {
		t.Fatalf("decode completed consultation: %v", err)
	}
	if completed["status"] != "completed" {
		t.Fatalf("consultation status = %v, want completed", completed["status"])
	}
	if completed["disposition"] != "discharged" {
		t.Fatalf("consultation disposition = %v, want discharged", completed["disposition"])
	}

	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 2 {
		t.Fatalf("triage events = %d, want 2", got)
	}
	if got := countStreamEvents(t, "consultation", ticketID); got != 2 {
		t.Fatalf("consultation events = %d, want 2", got)
	}
}
