//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	consultationpersistence "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	receptionpersistence "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

func testCrypto(t *testing.T) (*encryptionpostgres.Store, *envelope.Envelope) {
	t.Helper()
	keyring, err := local.NewKeyringFromMap(map[string][]byte{testConfig.KEKID: testConfig.KEKKey}, testConfig.KEKID)
	if err != nil {
		t.Fatalf("local keyring: %v", err)
	}
	env := envelope.New(keyring, aesgcm.New())
	keyStore := encryptionpostgres.NewStore(env, encryptionpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	})
	return keyStore, env
}

func loadPersistedEvents(t *testing.T, schema, streamType, streamID string) []store.PersistedEvent {
	t.Helper()
	query := fmt.Sprintf(`
		SELECT event_id::text, stream_type, stream_id, stream_version, global_position,
		       event_type, event_version, payload, trace_id, causation_id, metadata, created_at
		FROM %s.events
		WHERE stream_type = $1 AND stream_id = $2
		ORDER BY stream_version`, schema)
	rows, err := testPool.Query(context.Background(), query, streamType, streamID)
	if err != nil {
		t.Fatalf("query %s events: %v", schema, err)
	}
	defer rows.Close()
	var out []store.PersistedEvent
	for rows.Next() {
		var (
			eventIDText string
			pe          store.PersistedEvent
			traceID     sql.NullString
			causationID sql.NullString
		)
		if scanErr := rows.Scan(
			&eventIDText,
			&pe.StreamType,
			&pe.StreamID,
			&pe.StreamVersion,
			&pe.GlobalPosition,
			&pe.EventType,
			&pe.EventVersion,
			&pe.Payload,
			&traceID,
			&causationID,
			&pe.Metadata,
			&pe.CreatedAt,
		); scanErr != nil {
			t.Fatalf("scan persisted event: %v", scanErr)
		}
		parsedID, parseErr := uuid.Parse(eventIDText)
		if parseErr != nil {
			t.Fatalf("parse event id %q: %v", eventIDText, parseErr)
		}
		pe.EventID = parsedID
		if traceID.Valid {
			pe.TraceID = store.NullString{String: traceID.String, Valid: true}
		}
		if causationID.Valid {
			pe.CausationID = store.NullString{String: causationID.String, Valid: true}
		}
		out = append(out, pe)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate %s events: %v", schema, err)
	}
	return out
}

func decodeReceptionEvents(t *testing.T, events []store.PersistedEvent) []any {
	t.Helper()
	keyStore, env := testCrypto(t)
	codec, err := receptionpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		t.Fatalf("reception event codec: %v", err)
	}
	decoded, err := codec.Decode(context.Background(), testPool, events)
	if err != nil {
		t.Fatalf("decode reception events: %v", err)
	}
	out := make([]any, len(decoded))
	for i, ev := range decoded {
		out[i] = ev
	}
	return out
}

func decodeConsultationEvents(t *testing.T, events []store.PersistedEvent) []any {
	t.Helper()
	keyStore, env := testCrypto(t)
	codec, err := consultationpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		t.Fatalf("consultation event codec: %v", err)
	}
	decoded, err := codec.Decode(context.Background(), testPool, events)
	if err != nil {
		t.Fatalf("decode consultation events: %v", err)
	}
	out := make([]any, len(decoded))
	for i, ev := range decoded {
		out[i] = ev
	}
	return out
}

func containsPlaintext(events []store.PersistedEvent, secrets ...string) bool {
	for _, ev := range events {
		for _, secret := range secrets {
			if strings.Contains(string(ev.Payload), secret) {
				return true
			}
		}
	}
	return false
}

func assertErrorIs(t *testing.T, err error, targets ...error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error matching %v, got nil", targets)
	}
	for _, target := range targets {
		if !errors.Is(err, target) {
			t.Fatalf("error %v does not match %v", err, target)
		}
	}
}

func assertErrorNotIs(t *testing.T, err error, targets ...error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	for _, target := range targets {
		if errors.Is(err, target) {
			t.Fatalf("error %v unexpectedly matches %v", err, target)
		}
	}
}
