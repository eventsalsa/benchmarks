//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestCompleteBeforeStartRejected(t *testing.T) {
	consultationID := newID(t, "consultation-missing")

	rec := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/complete",
		body: map[string]any{
			"physician_id": "physician-1",
			"disposition":  "discharged",
			"completed_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:    "Physician",
		actor:   "physician-1",
		flowKey: "complete-before-start-rejected",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("complete unknown consultation status = %d, want 404, body = %s", rec.Code, rec.Body.String())
	}
	if got := countStreamEvents(t, "consultation", consultationID); got != 0 {
		t.Fatalf("consultation events = %d, want 0", got)
	}
}

func TestHandOverConsultation(t *testing.T) {
	ticketID := newID(t, "ticket-handover")
	patientID := newID(t, "patient-handover")

	checkIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "Margaret Hamilton",
			"contact_phone": "+1-555-0120",
			"complaint":     "Fracture",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Receptionist",
		actor: "receptionist-1",
	})
	if checkIn.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
	}

	assess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body: map[string]any{
			"priority":        "standard",
			"heart_rate_bpm":  78,
			"temperature_c10": 368,
			"assessed_by":     "nurse-1",
			"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Nurse",
		actor: "nurse-1",
	})
	if assess.Code != http.StatusOK {
		t.Fatalf("assess status = %d, want 200, body = %s", assess.Code, assess.Body.String())
	}

	started := waitForConsultationStatus(t, ticketID, "started")
	if started["assigned_physician_id"] != "" {
		t.Fatalf("assigned_physician_id before hand-over = %v, want empty", started["assigned_physician_id"])
	}

	handOver := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + ticketID + "/hand-over",
		body: map[string]any{
			"from_physician_id": "physician-1",
			"to_physician_id":   "physician-2",
			"reason":            "shift change",
			"handed_over_at":    time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:    "Physician",
		actor:   "physician-1",
		flowKey: "hand-over-consultation",
	})
	if handOver.Code != http.StatusOK {
		t.Fatalf("hand-over status = %d, want 200, body = %s", handOver.Code, handOver.Body.String())
	}

	getResp := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/consultations/" + ticketID,
		role:   "Physician",
		actor:  "physician-1",
	})
	if getResp.Code != http.StatusOK {
		t.Fatalf("get consultation status = %d, want 200, body = %s", getResp.Code, getResp.Body.String())
	}
	var view map[string]any
	if err := json.Unmarshal(getResp.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode consultation response: %v", err)
	}
	if view["assigned_physician_id"] != "physician-2" {
		t.Fatalf("assigned_physician_id = %v, want physician-2", view["assigned_physician_id"])
	}
	if view["status"] != "started" {
		t.Fatalf("consultation status = %v, want started", view["status"])
	}
	if got := countStreamEvents(t, "consultation", ticketID); got != 2 {
		t.Fatalf("consultation events = %d, want 2", got)
	}
}

func waitForConsultationStatus(t *testing.T, consultationID, wantStatus string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec := doRequest(t, requestSpec{
			method: http.MethodGet,
			path:   "/consultations/" + consultationID,
			role:   "Nurse",
			actor:  "nurse-1",
		})
		if rec.Code == http.StatusOK {
			var view map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
				t.Fatalf("decode consultation response: %v", err)
			}
			if view["status"] == wantStatus {
				return view
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("consultation %q did not reach status %q within 5s", consultationID, wantStatus)
	return nil
}
