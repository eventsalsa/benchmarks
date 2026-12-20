//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestDuplicateCheckInNoop(t *testing.T) {
	ticketID := newID(t, "ticket-dup")
	patientID := newID(t, "patient-dup")
	phone := "+1-555-0101"

	body := map[string]any{
		"ticket_id":     ticketID,
		"patient_id":    patientID,
		"patient_name":  "Ada Lovelace",
		"contact_phone": phone,
		"complaint":     "Fever",
		"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
	}

	first := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body:   body,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if first.Code != http.StatusCreated {
		t.Fatalf("first check-in status = %d, want 201, body = %s", first.Code, first.Body.String())
	}

	repeat := doRequest(t, requestSpec{
		method:  http.MethodPost,
		path:    "/triage/tickets",
		body:    body,
		role:    "Receptionist",
		actor:   "receptionist-1",
		flowKey: "duplicate-check-in-noop",
	})
	if repeat.Code != http.StatusCreated {
		t.Fatalf("repeat check-in status = %d, want 201, body = %s", repeat.Code, repeat.Body.String())
	}

	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 1 {
		t.Fatalf("triage_ticket events = %d, want 1", got)
	}

	var payload []byte
	err := testApp.Pool.QueryRow(context.Background(),
		`SELECT payload FROM events WHERE stream_type = $1 AND stream_id = $2 ORDER BY stream_version LIMIT 1`,
		"triage_ticket", ticketID,
	).Scan(&payload)
	if err != nil {
		t.Fatalf("load PatientCheckedIn payload: %v", err)
	}
	if bytes.Contains(payload, []byte(phone)) {
		t.Fatalf("events.payload contains plaintext contact_phone %q", phone)
	}

	getRec := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/tickets/" + ticketID,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if getRec.Code != http.StatusOK {
		t.Fatalf("get ticket status = %d, want 200, body = %s", getRec.Code, getRec.Body.String())
	}
	var view map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode get ticket response: %v", err)
	}
	if view["contact_phone"] != phone {
		t.Fatalf("ticket contact_phone = %v, want %q", view["contact_phone"], phone)
	}
	if view["contact_erased"] != false {
		t.Fatalf("ticket contact_erased = %v, want false", view["contact_erased"])
	}
	if view["status"] != "checked_in" {
		t.Fatalf("ticket status = %v, want checked_in", view["status"])
	}

	queueRec := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/queue",
		role:   "Nurse",
		actor:  "nurse-1",
	})
	if queueRec.Code != http.StatusOK {
		t.Fatalf("list queue status = %d, want 200, body = %s", queueRec.Code, queueRec.Body.String())
	}
	var queue []map[string]any
	if err := json.Unmarshal(queueRec.Body.Bytes(), &queue); err != nil {
		t.Fatalf("decode queue response: %v", err)
	}
	found := false
	for _, item := range queue {
		if item["ticket_id"] == ticketID {
			found = true
			if _, exists := item["contact_phone"]; exists {
				t.Fatalf("triage queue item unexpectedly exposes contact_phone")
			}
			if item["contact_erased"] != false {
				t.Fatalf("queue contact_erased = %v, want false", item["contact_erased"])
			}
		}
	}
	if !found {
		t.Fatalf("ticket %q not found in triage queue", ticketID)
	}
}

func TestInvalidCheckInRejected(t *testing.T) {
	ticketID := newID(t, "ticket-invalid")
	body := map[string]any{
		"ticket_id":     ticketID,
		"patient_id":    newID(t, "patient-invalid"),
		"patient_name":  "Grace Hopper",
		"contact_phone": "+1-555-0102",
		"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
	}

	rec := doRequest(t, requestSpec{
		method:  http.MethodPost,
		path:    "/triage/tickets",
		body:    body,
		role:    "Receptionist",
		actor:   "receptionist-1",
		flowKey: "invalid-check-in-rejected",
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid check-in status = %d, want 422, body = %s", rec.Code, rec.Body.String())
	}
	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 0 {
		t.Fatalf("triage_ticket events = %d, want 0", got)
	}
}

func TestAssessBeforeCheckInRejected(t *testing.T) {
	ticketID := newID(t, "ticket-missing")

	rec := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body: map[string]any{
			"priority":        "urgent",
			"heart_rate_bpm":  100,
			"temperature_c10": 380,
			"assessed_by":     "nurse-1",
			"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:    "Nurse",
		actor:   "nurse-1",
		flowKey: "assess-before-check-in-rejected",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("assess unknown ticket status = %d, want 404, body = %s", rec.Code, rec.Body.String())
	}
	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 0 {
		t.Fatalf("triage_ticket events = %d, want 0", got)
	}
}

func TestErasePatientContact(t *testing.T) {
	ticketID := newID(t, "ticket-erase")
	patientID := newID(t, "patient-erase")
	phone := "+1-555-0111"

	checkIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "Radia Perlman",
			"contact_phone": phone,
			"complaint":     "Sprain",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Receptionist",
		actor: "receptionist-1",
	})
	if checkIn.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
	}
	if got := encryptionKeyCount(t, patientID); got != 1 {
		t.Fatalf("encryption keys before erasure = %d, want 1", got)
	}

	eraseBody := map[string]any{
		"erased_at": time.Now().UTC().Format(time.RFC3339Nano),
	}
	erase := doRequest(t, requestSpec{
		method:  http.MethodPost,
		path:    "/triage/tickets/" + ticketID + "/erase-contact",
		body:    eraseBody,
		role:    "Receptionist",
		actor:   "receptionist-1",
		flowKey: "erase-patient-contact",
	})
	if erase.Code != http.StatusOK {
		t.Fatalf("erase-contact status = %d, want 200, body = %s", erase.Code, erase.Body.String())
	}
	var eraseResp map[string]any
	if err := json.Unmarshal(erase.Body.Bytes(), &eraseResp); err != nil {
		t.Fatalf("decode erase-contact response: %v", err)
	}
	if eraseResp["ticket_id"] != ticketID || eraseResp["contact_erased"] != true {
		t.Fatalf("unexpected erase-contact response: %v", eraseResp)
	}

	if got := encryptionKeyCount(t, patientID); got != 0 {
		t.Fatalf("encryption keys after erasure = %d, want 0", got)
	}
	if got := erasedPatientCount(t, patientID); got != 1 {
		t.Fatalf("triage_erased_patients rows = %d, want 1", got)
	}

	getRec := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/tickets/" + ticketID,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if getRec.Code != http.StatusOK {
		t.Fatalf("get erased ticket status = %d, want 200, body = %s", getRec.Code, getRec.Body.String())
	}
	var view map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode erased ticket response: %v", err)
	}
	if view["contact_phone"] != "" {
		t.Fatalf("erased ticket contact_phone = %v, want empty", view["contact_phone"])
	}
	if view["contact_erased"] != true {
		t.Fatalf("erased ticket contact_erased = %v, want true", view["contact_erased"])
	}

	repeatErase := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/erase-contact",
		body:   eraseBody,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if repeatErase.Code != http.StatusOK {
		t.Fatalf("repeat erase-contact status = %d, want 200, body = %s", repeatErase.Code, repeatErase.Body.String())
	}
	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 2 {
		t.Fatalf("triage_ticket events after repeat erase = %d, want 2", got)
	}

	newTicketID := newID(t, "ticket-erase-new")
	newCheckIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     newTicketID,
			"patient_id":    patientID,
			"patient_name":  "Radia Perlman",
			"contact_phone": phone,
			"complaint":     "Follow-up",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Receptionist",
		actor: "receptionist-1",
	})
	if newCheckIn.Code != http.StatusConflict {
		t.Fatalf("check-in for erased patient status = %d, want 409, body = %s", newCheckIn.Code, newCheckIn.Body.String())
	}
	if got := encryptionKeyCount(t, patientID); got != 0 {
		t.Fatalf("encryption keys after rejected check-in = %d, want 0 (zero resurrection)", got)
	}
	if got := countStreamEvents(t, "triage_ticket", newTicketID); got != 0 {
		t.Fatalf("rejected check-in events = %d, want 0", got)
	}
}

func TestAuthAndQueriesUntraced(t *testing.T) {
	ticketID := newID(t, "ticket-auth")
	body := map[string]any{
		"ticket_id":     ticketID,
		"patient_id":    newID(t, "patient-auth"),
		"patient_name":  "Alan Turing",
		"contact_phone": "+1-555-0103",
		"complaint":     "Headache",
		"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
	}

	missing := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body:   body,
	})
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing headers status = %d, want 401", missing.Code)
	}

	missingActor := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body:   body,
		role:   "Receptionist",
	})
	if missingActor.Code != http.StatusUnauthorized {
		t.Fatalf("missing actor status = %d, want 401", missingActor.Code)
	}

	wrongRole := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body:   body,
		role:   "Nurse",
		actor:  "nurse-1",
	})
	if wrongRole.Code != http.StatusForbidden {
		t.Fatalf("wrong role status = %d, want 403", wrongRole.Code)
	}

	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 0 {
		t.Fatalf("auth-rejected requests created %d events, want 0", got)
	}

	queueRec := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/queue",
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if queueRec.Code != http.StatusOK {
		t.Fatalf("queue with receptionist status = %d, want 200", queueRec.Code)
	}

	consultDenied := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/consultations/" + ticketID,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if consultDenied.Code != http.StatusForbidden {
		t.Fatalf("consultation with receptionist status = %d, want 403", consultDenied.Code)
	}

	missingTicket := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/tickets/" + ticketID,
		role:   "Physician",
		actor:  "physician-1",
	})
	if missingTicket.Code != http.StatusNotFound {
		t.Fatalf("unknown ticket status = %d, want 404", missingTicket.Code)
	}

	missingConsult := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/consultations/" + ticketID,
		role:   "Nurse",
		actor:  "nurse-1",
	})
	if missingConsult.Code != http.StatusNotFound {
		t.Fatalf("unknown consultation status = %d, want 404", missingConsult.Code)
	}
}

func encryptionKeyCount(t *testing.T, patientID string) int {
	t.Helper()
	var count int
	err := testApp.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM public.encryption_keys WHERE scope = $1 AND scope_id = $2`,
		"triage.patient_contact", patientID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count encryption keys: %v", err)
	}
	return count
}

func erasedPatientCount(t *testing.T, patientID string) int {
	t.Helper()
	var count int
	err := testApp.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM triage_erased_patients WHERE patient_id = $1`,
		patientID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count triage_erased_patients: %v", err)
	}
	return count
}
