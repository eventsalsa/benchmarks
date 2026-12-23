//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"
)

func TestConsultationLifecycleAndTrace(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("consult-patient")
	env.registerPatient(patientID, "Mary Jackson", "1921-04-09", patientID+"@example.com", "555-0201")

	waitForConsultationPatient(env, patientID, "registered")
	var profile struct {
		PatientID   string `json:"patientId"`
		Status      string `json:"status"`
		FullName    string `json:"fullName"`
		DateOfBirth string `json:"dateOfBirth"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
	}
	env.mustJSON(http.MethodGet, "/consultation-patients/"+patientID, clinicianToken, nil, nil, http.StatusOK, &profile)
	if profile.FullName != "Mary Jackson" || profile.DateOfBirth != "1921-04-09" || profile.Email != patientID+"@example.com" || profile.Phone != "555-0201" {
		t.Fatalf("unexpected consultation patient profile: %+v", profile)
	}

	status, _ := env.request(http.MethodGet, "/consultation-patients/"+patientID, "", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("consultation patient without token status = %d, want 401", status)
	}
	status, _ = env.request(http.MethodGet, "/consultation-patients/"+patientID, receptionistToken, nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("consultation patient wrong role status = %d, want 403", status)
	}

	consultationID := unique("consult")
	var created struct {
		ConsultationID string    `json:"consultationId"`
		PatientID      string    `json:"patientId"`
		ClinicianID    string    `json:"clinicianId"`
		Notes          string    `json:"notes"`
		Diagnosis      string    `json:"diagnosis"`
		RecordedAt     time.Time `json:"recordedAt"`
		Status         string    `json:"status"`
	}
	recordFlow := env.withFlow("record-consultation")
	recordFlow.mustJSON(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": consultationID,
		"patientId":      patientID,
		"clinicianId":    "clinician-1",
		"notes":          "Patient reports mild symptoms.",
		"diagnosis":      "Seasonal allergy",
	}, nil, http.StatusCreated, &created)
	if created.ConsultationID != consultationID || created.PatientID != patientID || created.Notes != "Patient reports mild symptoms." || created.Status != "recorded" {
		t.Fatalf("unexpected created consultation: %+v", created)
	}

	status, _ = env.request(http.MethodPost, "/consultations", receptionistToken, map[string]any{
		"consultationId": unique("consult"), "patientId": patientID, "clinicianId": "clinician-1", "notes": "x", "diagnosis": "y",
	}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("wrong role record consultation status = %d, want 403", status)
	}

	var fetched struct {
		ConsultationID string `json:"consultationId"`
		Notes          string `json:"notes"`
		Diagnosis      string `json:"diagnosis"`
		Status         string `json:"status"`
	}
	env.mustJSON(http.MethodGet, "/consultations/"+consultationID, clinicianToken, nil, nil, http.StatusOK, &fetched)
	if fetched.Notes != "Patient reports mild symptoms." || fetched.Diagnosis != "Seasonal allergy" || fetched.Status != "recorded" {
		t.Fatalf("unexpected fetched consultation: %+v", fetched)
	}

	var listed struct {
		Consultations []struct {
			ConsultationID string `json:"consultationId"`
		} `json:"consultations"`
	}
	env.mustJSON(http.MethodGet, "/patients/"+patientID+"/consultations", clinicianToken, nil, nil, http.StatusOK, &listed)
	if len(listed.Consultations) != 1 || listed.Consultations[0].ConsultationID != consultationID {
		t.Fatalf("unexpected consultation list: %+v", listed)
	}

	status, _ = env.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": consultationID, "patientId": patientID, "clinicianId": "clinician-1", "notes": "dup", "diagnosis": "dup",
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("duplicate consultation status = %d, want 409", status)
	}
	status, _ = env.request(http.MethodGet, "/consultations/"+unique("missing"), clinicianToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("missing consultation status = %d, want 404", status)
	}
	status, _ = env.request(http.MethodGet, "/patients/"+unique("missing-patient")+"/consultations", clinicianToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("missing consultation patient listing status = %d, want 404", status)
	}

	invalidFlow := env.withFlow("record-consultation-invalid-rejected")
	status, _ = invalidFlow.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": unique("invalid-consult"), "patientId": patientID, "clinicianId": "clinician-1", "notes": "   ", "diagnosis": "Valid",
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid consultation status = %d, want 400", status)
	}

	unknownPatientFlow := env.withFlow("record-consultation-unknown-patient-rejected")
	status, _ = unknownPatientFlow.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": unique("unknown-consult"), "patientId": unique("missing-patient"), "clinicianId": "clinician-1", "notes": "notes", "diagnosis": "diagnosis",
	}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown consultation patient status = %d, want 404", status)
	}
	status, _ = env.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
		"consultationId": unique("blank-patient-consult"), "patientId": "   ", "clinicianId": "clinician-1", "notes": "notes", "diagnosis": "diagnosis",
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("whitespace consultation patient status = %d, want 400", status)
	}
}
