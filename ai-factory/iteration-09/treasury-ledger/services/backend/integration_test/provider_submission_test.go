//go:build integration

package integration_test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestProviderSubmissionRetriesAndPoison(t *testing.T) {
	env := startTestEnv(t, nil)
	env.provider.setStatus(http.StatusInternalServerError)

	status, created, body := env.createTransfer(customerAToken, 5000)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	var poisonRows []string
	waitFor(t, 20*time.Second, "provider submission poison record", func() bool {
		rows, err := env.pool.Query(env.ctx, `SELECT handler_name FROM transfers.consumer_poison WHERE stream_id = $1`, created.TransferID)
		if err != nil {
			return false
		}
		defer rows.Close()
		var found []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err == nil {
				found = append(found, name)
			}
		}
		poisonRows = found
		return len(found) > 0
	})
	if len(poisonRows) != 1 || poisonRows[0] != "transfers.provider_submission" {
		t.Fatalf("unexpected poison rows: %v", poisonRows)
	}
	if got := len(env.provider.submissionsSnapshot()); got != 5 {
		t.Fatalf("provider submission attempts = %d, want exactly 5", got)
	}
	var (
		handlerName   string
		streamType    string
		streamID      string
		eventType     string
		eventID       string
		eventVersion  int
		errorMessage  string
		globalPos     int64
		streamVersion int64
		traceID       sql.NullString
		causationID   sql.NullString
		metadata      sql.NullString
		eventCreated  sql.NullTime
	)
	if err := env.pool.QueryRow(env.ctx, `
		SELECT handler_name, stream_type, stream_id, event_type, event_id::text, event_version,
		       error_message, global_position, stream_version, trace_id, causation_id,
		       metadata::text, event_created_at
		FROM transfers.consumer_poison
		WHERE stream_id = $1
	`, created.TransferID).Scan(
		&handlerName, &streamType, &streamID, &eventType, &eventID, &eventVersion,
		&errorMessage, &globalPos, &streamVersion, &traceID, &causationID, &metadata, &eventCreated,
	); err != nil {
		t.Fatalf("select poison envelope metadata: %v", err)
	}
	if handlerName != "transfers.provider_submission" || streamType != "Transfer" || streamID != created.TransferID ||
		eventType != "TransferCreated" || eventVersion != 1 || eventID == "" {
		t.Fatalf("unexpected poison envelope identity: handler=%s stream=%s/%s event=%s/v%d id=%s",
			handlerName, streamType, streamID, eventType, eventVersion, eventID)
	}
	if globalPos <= 0 || streamVersion != 1 {
		t.Fatalf("poison envelope position = %d, stream_version = %d, want positive/1", globalPos, streamVersion)
	}
	if !traceID.Valid || traceID.String == "" || !causationID.Valid || causationID.String == "" {
		t.Fatalf("poison envelope trace/causation not retained: trace=%+v causation=%+v", traceID, causationID)
	}
	if !metadata.Valid || metadata.String == "" || !json.Valid([]byte(metadata.String)) {
		t.Fatalf("poison envelope metadata not retained as JSON: %+v", metadata)
	}
	if !eventCreated.Valid || eventCreated.Time.IsZero() {
		t.Fatalf("poison envelope event_created_at not retained: %+v", eventCreated)
	}
	ensureNoPlaintext(t, []byte(errorMessage), "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
	ensureNoPlaintext(t, []byte(metadata.String), "000123456789", "987654321000", "Alice Example", "Bob Example", "021000021")
}
