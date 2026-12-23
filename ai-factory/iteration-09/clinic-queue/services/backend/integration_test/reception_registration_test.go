//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"
)

func TestReceptionPatientRegistrationAndAuth(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("patient")

	status, _ := env.request(http.MethodGet, "/healthz", "", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("health status = %d", status)
	}
	status, _ = env.request(http.MethodPost, "/patients", "", map[string]any{}, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", status)
	}
	status, _ = env.request(http.MethodPost, "/patients", "unknown-token", map[string]any{}, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unknown token status = %d, want 401", status)
	}
	status, _ = env.request(http.MethodPost, "/patients", adminToken, map[string]any{
		"patientId": patientID, "fullName": "Ada", "dateOfBirth": "1990-01-02", "email": "ada@example.com", "phone": "555",
	}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("wrong role status = %d, want 403", status)
	}

	var created struct {
		PatientID    string    `json:"patientId"`
		Status       string    `json:"status"`
		FullName     string    `json:"fullName"`
		DateOfBirth  string    `json:"dateOfBirth"`
		Email        string    `json:"email"`
		Phone        string    `json:"phone"`
		RegisteredAt time.Time `json:"registeredAt"`
	}
	registrationFlow := env.withFlow("patient-registration")
	registrationFlow.mustJSON(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": patientID, "fullName": " Ada Lovelace ", "dateOfBirth": "1990-01-02",
		"email": " ADA@Example.com ", "phone": "555-0100",
	}, nil, http.StatusCreated, &created)
	if created.PatientID != patientID || created.Status != "active" || created.FullName != "Ada Lovelace" || created.Email != "ada@example.com" {
		t.Fatalf("unexpected created patient: %+v", created)
	}
	waitForConsultationPatient(env, patientID, "registered")

	var fetched struct {
		PatientID string `json:"patientId"`
		Status    string `json:"status"`
		Email     string `json:"email"`
	}
	env.mustJSON(http.MethodGet, "/patients/"+patientID, receptionistToken, nil, nil, http.StatusOK, &fetched)
	if fetched.PatientID != patientID || fetched.Email != "ada@example.com" {
		t.Fatalf("unexpected fetched patient: %+v", fetched)
	}

	duplicateEmailFlow := env.withFlow("patient-registration-duplicate-email-rejected")
	status, _ = duplicateEmailFlow.request(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": unique("other"), "fullName": "Other", "dateOfBirth": "1990-01-02",
		"email": "ada@example.com", "phone": "555",
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("duplicate email status = %d, want 409", status)
	}
	status, _ = env.request(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": patientID, "fullName": "Ada", "dateOfBirth": "1990-01-02",
		"email": "new@example.com", "phone": "555",
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("duplicate patient id status = %d, want 409", status)
	}
	invalidProfileFlow := env.withFlow("patient-registration-invalid-profile-rejected")
	status, _ = invalidProfileFlow.request(http.MethodPost, "/patients", receptionistToken, map[string]any{
		"patientId": unique("invalid"), "fullName": "Ada", "dateOfBirth": "not-a-date",
		"email": "invalid@example.com", "phone": "555",
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid profile status = %d, want 400", status)
	}
}
