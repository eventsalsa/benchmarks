//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

type httpResult struct {
	Status int
	Body   string
}

func bearerToken(t *testing.T, role string) string {
	t.Helper()
	token, err := rest.SignToken(testConfig.AuthHMACSecret, rest.TokenClaims{
		Subject:   "user-" + role,
		Role:      role,
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return token
}

func callAPI(t *testing.T, method, path, role, flowKey, body string) httpResult {
	t.Helper()
	return callAPIBase(t, testServer.URL, method, path, role, flowKey, body)
}

func callAPIBase(t *testing.T, baseURL, method, path, role, flowKey, body string) httpResult {
	t.Helper()
	authHeader := ""
	if role != "" {
		authHeader = "Bearer " + bearerToken(t, role)
	}
	return rawAPI(t, baseURL, method, path, authHeader, flowKey, body)
}

func rawAPI(t *testing.T, baseURL, method, path, authHeader, flowKey, body string) httpResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request %s %s: %v", method, path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if flowKey != "" {
		req.Header.Set(flowHeader, flowKey)
	}
	resp, err := testClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return httpResult{Status: resp.StatusCode, Body: string(payload)}
}

func expectStatus(t *testing.T, got httpResult, want int) string {
	t.Helper()
	if got.Status != want {
		t.Fatalf("status = %d, want %d, body = %s", got.Status, want, got.Body)
	}
	return got.Body
}

func nowTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func registerBody(id, fullName, phone string) string {
	return fmt.Sprintf(`{"patient_id":%q,"full_name":%q,"contact_phone":%q,"registered_at":%q}`,
		id, fullName, phone, nowTimestamp())
}

func registerPatient(t *testing.T, flowKey, id, fullName, phone string) httpResult {
	t.Helper()
	return callAPI(t, http.MethodPost, "/v1/patients", rest.RoleReceptionist, flowKey, registerBody(id, fullName, phone))
}

func updateContact(t *testing.T, flowKey, id, phone string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"contact_phone":%q,"updated_at":%q}`, phone, nowTimestamp())
	return callAPI(t, http.MethodPatch, "/v1/patients/"+id+"/contact", rest.RoleReceptionist, flowKey, body)
}

func erasePatient(t *testing.T, flowKey, id string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"erased_at":%q}`, nowTimestamp())
	return callAPI(t, http.MethodDelete, "/v1/patients/"+id, rest.RolePrivacyOfficer, flowKey, body)
}

func checkInPatient(t *testing.T, flowKey, entryID, patientID, priority, reason string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"entry_id":%q,"patient_id":%q,"priority":%q,"visit_reason":%q,"checked_in_at":%q}`,
		entryID, patientID, priority, reason, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/queue-entries", rest.RoleReceptionist, flowKey, body)
}

func callQueueEntry(t *testing.T, flowKey, entryID, room string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"room":%q,"called_at":%q}`, room, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/queue-entries/"+entryID+"/call", rest.RoleReceptionist, flowKey, body)
}

func cancelQueueEntry(t *testing.T, flowKey, entryID, reason string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"reason_code":%q,"cancelled_at":%q}`, reason, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/queue-entries/"+entryID+"/cancel", rest.RoleReceptionist, flowKey, body)
}

func markNoShow(t *testing.T, flowKey, entryID string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"marked_at":%q}`, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/queue-entries/"+entryID+"/no-show", rest.RoleReceptionist, flowKey, body)
}

func startConsultation(t *testing.T, flowKey, consultationID, clinicianID, billingRef string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"clinician_id":%q,"billing_ref":%q,"started_at":%q}`, clinicianID, billingRef, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/consultations/"+consultationID+"/start", rest.RoleClinician, flowKey, body)
}

func recordClinicalNote(t *testing.T, flowKey, consultationID, noteID, noteText string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"note_id":%q,"note_text":%q,"recorded_at":%q}`, noteID, noteText, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/consultations/"+consultationID+"/notes", rest.RoleClinician, flowKey, body)
}

func completeConsultation(t *testing.T, flowKey, consultationID, outcome string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"outcome":%q,"completed_at":%q}`, outcome, nowTimestamp())
	return callAPI(t, http.MethodPost, "/v1/consultations/"+consultationID+"/complete", rest.RoleClinician, flowKey, body)
}

func scheduleFollowUpHTTP(t *testing.T, flowKey, followUpID, consultationID, patientID, scheduledFor, scheduledAt, instructions string) httpResult {
	t.Helper()
	body := fmt.Sprintf(
		`{"follow_up_id":%q,"consultation_id":%q,"patient_id":%q,"scheduled_for":%q,"instructions":%q,"scheduled_at":%q}`,
		followUpID, consultationID, patientID, scheduledFor, instructions, scheduledAt,
	)
	return callAPI(t, http.MethodPost, "/v1/follow-ups", rest.RoleClinician, flowKey, body)
}

func cancelFollowUpHTTP(t *testing.T, flowKey, followUpID, reasonCode, cancelledAt string) httpResult {
	t.Helper()
	body := fmt.Sprintf(`{"reason_code":%q,"cancelled_at":%q}`, reasonCode, cancelledAt)
	return callAPI(t, http.MethodPost, "/v1/follow-ups/"+followUpID+"/cancel", rest.RoleClinician, flowKey, body)
}

func getFollowUpJSON(t *testing.T, id string) map[string]any {
	t.Helper()
	resp := callAPI(t, http.MethodGet, "/v1/follow-ups/"+id, rest.RoleClinician, "", "")
	body := expectStatus(t, resp, http.StatusOK)
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode follow-up response: %v body=%s", err, body)
	}
	return out
}

func getPatientJSON(t *testing.T, id string) map[string]any {
	t.Helper()
	resp := callAPI(t, http.MethodGet, "/v1/patients/"+id, rest.RoleReceptionist, "", "")
	body := expectStatus(t, resp, http.StatusOK)
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode patient response: %v body=%s", err, body)
	}
	return out
}

func getConsultationJSON(t *testing.T, id string) map[string]any {
	t.Helper()
	resp := callAPI(t, http.MethodGet, "/v1/consultations/"+id, rest.RoleClinician, "", "")
	body := expectStatus(t, resp, http.StatusOK)
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode consultation response: %v body=%s", err, body)
	}
	return out
}

func registerPatientOK(t *testing.T, id, fullName, phone string) {
	t.Helper()
	expectStatus(t, registerPatient(t, "", id, fullName, phone), http.StatusNoContent)
}

func checkInOK(t *testing.T, entryID, patientID, priority, reason string) {
	t.Helper()
	expectStatus(t, checkInPatient(t, "", entryID, patientID, priority, reason), http.StatusNoContent)
}

func callQueueEntryOK(t *testing.T, entryID, room string) {
	t.Helper()
	expectStatus(t, callQueueEntry(t, "", entryID, room), http.StatusNoContent)
}

func requireErrorBody(t *testing.T, got httpResult, wantStatus int, wantCode string) {
	t.Helper()
	body := expectStatus(t, got, wantStatus)
	var payload map[string]string
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode error body %q: %v", body, err)
	}
	if payload["error"] != wantCode {
		t.Fatalf("error code = %q, want %q (body=%s)", payload["error"], wantCode, body)
	}
}
