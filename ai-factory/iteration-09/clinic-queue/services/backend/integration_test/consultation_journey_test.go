//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"
)

func TestPatientErasureJourney(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	flow := env.withFlow("patient-erasure-across-contexts")
	patientID := unique("journey")
	fullName := "Journey Patient"
	email := patientID + "@example.com"
	flow.mustJSON(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": patientID, "fullName": fullName, "dateOfBirth": "1975-03-04", "email": email, "phone": "555-0303",
	}, nil, http.StatusCreated, nil)
	waitForConsultationPatient(env, patientID, "registered")

	consultationID := unique("journey-consult")
	flow.mustJSON(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": consultationID, "patientId": patientID, "clinicianId": "clinician-1",
		"notes": "Journey notes", "diagnosis": "Journey diagnosis",
	}, nil, http.StatusCreated, nil)

	started := time.Now()
	status, _ := flow.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("journey erase status = %d, want 204", status)
	}
	waitForConsultationErasure(env, patientID)
	if elapsed := time.Since(started); elapsed > 30*time.Second {
		t.Fatalf("journey erasure took %s, want under 30s", elapsed)
	}
	var detail struct {
		Notes     string `json:"notes"`
		Diagnosis string `json:"diagnosis"`
		Status    string `json:"status"`
	}
	env.mustJSON(http.MethodGet, "/consultations/"+consultationID, clinicianToken, nil, nil, http.StatusOK, &detail)
	if detail.Notes != "" || detail.Diagnosis != "" || detail.Status != "erased" {
		t.Fatalf("journey consultation not redacted: %+v", detail)
	}
}
