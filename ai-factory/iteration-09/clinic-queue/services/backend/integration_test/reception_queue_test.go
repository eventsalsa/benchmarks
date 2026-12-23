//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

func TestReceptionQueueLifecycle(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("queue-patient")
	env.registerPatient(patientID, "Alan Turing", "1912-06-23", patientID+"@example.com", "555-0101")
	locationID := unique("loc")

	entryID := unique("entry")
	var entry struct {
		QueueEntryID string `json:"queueEntryId"`
		Status       string `json:"status"`
		LocationID   string `json:"locationId"`
		TicketNumber int64  `json:"ticketNumber"`
	}
	checkInFlow := env.withFlow("staff-check-in-patient")
	checkInFlow.mustJSON(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": entryID, "patientId": patientID, "locationId": locationID, "ticketNumber": 1,
	}, nil, http.StatusCreated, &entry)
	if entry.Status != "Waiting" || entry.QueueEntryID != entryID {
		t.Fatalf("unexpected queue entry: %+v", entry)
	}

	status, _ := env.request(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": unique("entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 1,
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("duplicate active ticket status = %d, want 409", status)
	}
	unavailableFlow := env.withFlow("check-in-unavailable-patient-rejected")
	status, _ = unavailableFlow.request(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": unique("entry"), "patientId": "unknown-patient", "locationId": locationID, "ticketNumber": 2,
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("unknown patient check-in status = %d, want 409", status)
	}
	invalidCheckInFlow := env.withFlow("check-in-invalid-queue-entry-rejected")
	status, _ = invalidCheckInFlow.request(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": unique("entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 0,
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid ticket status = %d, want 400", status)
	}
	status, _ = env.request(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": unique("entry"), "patientId": "   ", "locationId": locationID, "ticketNumber": 4,
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("whitespace patient check-in status = %d, want 400", status)
	}

	var list struct {
		Entries []struct {
			QueueEntryID string `json:"queueEntryId"`
			Status       string `json:"status"`
		} `json:"entries"`
	}
	env.mustJSON(http.MethodGet, "/queue?locationId="+locationID, receptionistToken, nil, nil, http.StatusOK, &list)
	if len(list.Entries) != 1 || list.Entries[0].QueueEntryID != entryID {
		t.Fatalf("unexpected queue list: %+v", list)
	}

	noShowRejectedFlow := env.withFlow("mark-queue-entry-no-show-rejected")
	status, _ = noShowRejectedFlow.request(http.MethodPost, "/queue-entries/"+entryID+"/no-show", receptionistToken, nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("no-show before call status = %d, want 409", status)
	}
	callFlow := env.withFlow("call-patient")
	status, _ = callFlow.request(http.MethodPost, "/queue-entries/"+entryID+"/call", receptionistToken, map[string]any{"priority": " URGENT "}, nil)
	if status != http.StatusNoContent {
		t.Fatalf("call status = %d, want 204", status)
	}
	var calledList struct {
		Entries []struct {
			QueueEntryID string `json:"queueEntryId"`
			Status       string `json:"status"`
			Priority     string `json:"priority"`
		} `json:"entries"`
	}
	env.mustJSON(http.MethodGet, "/queue?locationId="+locationID, receptionistToken, nil, nil, http.StatusOK, &calledList)
	if len(calledList.Entries) != 1 || calledList.Entries[0].Status != "Called" || calledList.Entries[0].Priority != "urgent" {
		t.Fatalf("called queue entry priority not persisted: %+v", calledList)
	}
	callRejectedFlow := env.withFlow("call-patient-not-waiting-rejected")
	status, _ = callRejectedFlow.request(http.MethodPost, "/queue-entries/"+entryID+"/call", receptionistToken, nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("double call status = %d, want 409", status)
	}
	noShowFlow := env.withFlow("mark-queue-entry-no-show")
	status, _ = noShowFlow.request(http.MethodPost, "/queue-entries/"+entryID+"/no-show", receptionistToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("no-show status = %d, want 204", status)
	}
	cancelTerminalFlow := env.withFlow("cancel-terminal-queue-entry-rejected")
	status, _ = cancelTerminalFlow.request(http.MethodPost, "/queue-entries/"+entryID+"/cancel", receptionistToken, nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("cancel terminal status = %d, want 409", status)
	}
	status, _ = env.request(http.MethodPost, "/queue-entries/"+unique("missing")+"/call", receptionistToken, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("call missing status = %d, want 404", status)
	}

	invalidPriorityEntry := unique("entry-priority")
	env.mustJSON(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": invalidPriorityEntry, "patientId": patientID, "locationId": locationID, "ticketNumber": 2,
	}, nil, http.StatusCreated, nil)
	invalidPriorityFlow := env.withFlow("call-patient-invalid-priority-rejected")
	status, _ = invalidPriorityFlow.request(http.MethodPost, "/queue-entries/"+invalidPriorityEntry+"/call", receptionistToken, map[string]any{"priority": "stat"}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("call with invalid priority status = %d, want 400", status)
	}

	second := unique("entry")
	env.mustJSON(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": second, "patientId": patientID, "locationId": locationID, "ticketNumber": 1,
	}, nil, http.StatusCreated, nil)
	cancelFlow := env.withFlow("cancel-queue-entry")
	status, _ = cancelFlow.request(http.MethodPost, "/queue-entries/"+second+"/cancel", receptionistToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("cancel waiting status = %d, want 204", status)
	}
	status, _ = env.request(http.MethodPost, "/queue-entries/"+second+"/cancel", receptionistToken, nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("cancel cancelled status = %d, want 409", status)
	}

	trimmedLocation := unique("loc-trim")
	trimmedEntryID := unique("entry-trim")
	var trimmedEntry struct {
		QueueEntryID string `json:"queueEntryId"`
		PatientID    string `json:"patientId"`
		LocationID   string `json:"locationId"`
	}
	env.mustJSON(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": "  " + trimmedEntryID + "  ",
		"patientId":    "  " + patientID + "  ",
		"locationId":   "  " + trimmedLocation + "  ",
		"ticketNumber": 20,
	}, nil, http.StatusCreated, &trimmedEntry)
	if trimmedEntry.QueueEntryID != trimmedEntryID || trimmedEntry.PatientID != patientID || trimmedEntry.LocationID != trimmedLocation {
		t.Fatalf("check-in response echoed untrimmed values: %+v", trimmedEntry)
	}
	var trimmedList struct {
		Entries []struct {
			QueueEntryID string `json:"queueEntryId"`
		} `json:"entries"`
	}
	env.mustJSON(http.MethodGet, "/queue?locationId="+trimmedLocation, receptionistToken, nil, nil, http.StatusOK, &trimmedList)
	if len(trimmedList.Entries) != 1 || trimmedList.Entries[0].QueueEntryID != trimmedEntryID {
		t.Fatalf("trimmed queue entry not persisted under trimmed identifiers: %+v", trimmedList)
	}

	status, _ = env.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("erase patient for queue test status = %d", status)
	}
	status, _ = env.request(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": unique("entry"), "patientId": patientID, "locationId": locationID, "ticketNumber": 3,
	}, nil)
	if status != http.StatusConflict {
		t.Fatalf("check-in erased patient status = %d, want 409", status)
	}
}
