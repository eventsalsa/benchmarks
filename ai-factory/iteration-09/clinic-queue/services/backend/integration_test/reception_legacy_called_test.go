//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReceptionLegacyPatientCalledV1StoredEventRemainsReadable(t *testing.T) {
	env := newTestEnv(t, bootstrapHooks())
	patientID := unique("legacy-called-patient")
	env.registerPatient(patientID, "Dorothy Vaughan", "1910-09-20", patientID+"@example.com", "555-0505")
	locationID := unique("legacy-called-loc")
	entryID := unique("legacy-called-entry")
	env.mustJSON(http.MethodPost, "/queue-entries", receptionistToken, map[string]any{
		"queueEntryId": entryID, "patientId": patientID, "locationId": locationID, "ticketNumber": 1,
	}, nil, http.StatusCreated, nil)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	calledAt := time.Now().UTC().Truncate(time.Second)
	payload, err := json.Marshal(map[string]any{
		"queue_entry_id": entryID,
		"patient_id":     patientID,
		"called_at":      calledAt,
	})
	if err != nil {
		t.Fatalf("marshal legacy event: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO reception.events
			(stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata, created_at)
		VALUES ('QueueEntry', $1, 2, $2, 'PatientCalled', 1, $3, '{}'::jsonb, $4)`,
		entryID, uuid.New(), payload, calledAt); err != nil {
		t.Fatalf("insert legacy v1 PatientCalled event: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE reception.stream_heads SET stream_version = 2
		WHERE stream_type = 'QueueEntry' AND stream_id = $1`, entryID); err != nil {
		t.Fatalf("update stream head for legacy event: %v", err)
	}

	status, _ := env.request(http.MethodPost, "/queue-entries/"+entryID+"/no-show", receptionistToken, nil, nil)
	if status != http.StatusNoContent {
		t.Fatalf("no-show after legacy v1 PatientCalled status = %d, want 204", status)
	}

	var list struct {
		Entries []struct {
			QueueEntryID string `json:"queueEntryId"`
			Status       string `json:"status"`
			Priority     string `json:"priority"`
		} `json:"entries"`
	}
	env.mustJSON(http.MethodGet, "/queue?locationId="+locationID, receptionistToken, nil, nil, http.StatusOK, &list)
	if len(list.Entries) != 1 {
		t.Fatalf("queue entries = %d, want 1", len(list.Entries))
	}
	if list.Entries[0].Status != "NoShow" || list.Entries[0].Priority != "routine" {
		t.Fatalf("legacy v1 event state = %+v, want NoShow/routine", list.Entries[0])
	}
}
