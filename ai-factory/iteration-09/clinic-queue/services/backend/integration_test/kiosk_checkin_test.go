//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

func TestKioskCheckInAuthenticationAndLocationScope(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("kiosk-patient")
	env.registerPatient(patientID, "Katherine Johnson", "1918-08-26", patientID+"@example.com", "555-0102")
	locationID := unique("clinic")
	credentialID := unique("cred")

	var issued struct {
		Secret string `json:"secret"`
	}
	env.mustJSON(http.MethodPost, "/kiosk-credentials", adminToken, map[string]any{
		"credentialId": credentialID, "kioskId": "kiosk-1", "locationId": locationID,
	}, nil, http.StatusCreated, &issued)
	if issued.Secret == "" {
		t.Fatalf("issued kiosk credential missing secret")
	}

	var entry struct {
		QueueEntryID string `json:"queueEntryId"`
		LocationID   string `json:"locationId"`
	}
	headers := map[string]string{"X-Kiosk-Credential-Id": credentialID, "X-Kiosk-Secret": issued.Secret}
	kioskFlow := env.withFlow("kiosk-check-in-patient")
	kioskFlow.mustJSON(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": unique("kiosk-entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 10,
	}, headers, http.StatusCreated, &entry)
	if entry.LocationID != locationID {
		t.Fatalf("kiosk check-in location = %q", entry.LocationID)
	}

	status, _ := env.request(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": unique("kiosk-entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 11,
	}, map[string]string{"X-Kiosk-Credential-Id": credentialID, "X-Kiosk-Secret": "wrong-secret"})
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong kiosk secret status = %d, want 401", status)
	}
	status, _ = env.request(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": unique("kiosk-entry"), "patientId": patientID, "locationId": "other-location", "ticketNumber": 12,
	}, headers)
	if status != http.StatusForbidden {
		t.Fatalf("kiosk location mismatch status = %d, want 403", status)
	}
	status, _ = env.request(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": unique("kiosk-entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 13,
	}, map[string]string{"X-Kiosk-Credential-Id": "unknown", "X-Kiosk-Secret": issued.Secret})
	if status != http.StatusUnauthorized {
		t.Fatalf("unknown kiosk credential status = %d, want 401", status)
	}

	var rotated struct {
		Secret string `json:"secret"`
	}
	env.mustJSON(http.MethodPost, "/kiosk-credentials/"+credentialID+"/rotate", adminToken, nil, nil, http.StatusOK, &rotated)
	if rotated.Secret == "" || rotated.Secret == issued.Secret {
		t.Fatalf("unexpected rotated secret")
	}
	status, _ = env.request(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": unique("kiosk-entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 14,
	}, headers)
	if status != http.StatusUnauthorized {
		t.Fatalf("old secret after rotation status = %d, want 401", status)
	}
	newHeaders := map[string]string{"X-Kiosk-Credential-Id": credentialID, "X-Kiosk-Secret": rotated.Secret}
	trimmedEntryID := unique("kiosk-entry-trim")
	var kioskEntry struct {
		QueueEntryID string `json:"queueEntryId"`
		PatientID    string `json:"patientId"`
		LocationID   string `json:"locationId"`
	}
	env.mustJSON(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": "  " + trimmedEntryID + "  ",
		"patientId":    "  " + patientID + "  ",
		"locationId":   locationID,
		"ticketNumber": 15,
	}, newHeaders, http.StatusCreated, &kioskEntry)
	if kioskEntry.QueueEntryID != trimmedEntryID || kioskEntry.PatientID != patientID || kioskEntry.LocationID != locationID {
		t.Fatalf("kiosk check-in response echoed untrimmed values: %+v", kioskEntry)
	}
	var kioskQueue struct {
		Entries []struct {
			QueueEntryID string `json:"queueEntryId"`
		} `json:"entries"`
	}
	env.mustJSON(http.MethodGet, "/queue?locationId="+locationID, receptionistToken, nil, nil, http.StatusOK, &kioskQueue)
	foundTrimmed := false
	for _, item := range kioskQueue.Entries {
		if item.QueueEntryID == trimmedEntryID {
			foundTrimmed = true
		}
	}
	if !foundTrimmed {
		t.Fatalf("kiosk check-in trimmed entry missing from queue: %+v", kioskQueue)
	}
	status, _ = env.request(http.MethodPost, "/kiosk/check-ins", "", map[string]any{
		"queueEntryId": unique("kiosk-entry"), "patientId": "   ", "locationId": locationID, "ticketNumber": 16,
	}, newHeaders)
	if status != http.StatusBadRequest {
		t.Fatalf("whitespace kiosk patient status = %d, want 400", status)
	}
}
