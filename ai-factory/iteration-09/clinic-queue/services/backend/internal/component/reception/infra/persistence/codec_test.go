package persistence

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"eventsalsa.dev/store"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	eventsv2 "clinicqueue.dev/backend/internal/component/reception/domain/events/v2"
)

func TestPatientCalledV1StoredEventUpcastsToV2(t *testing.T) {
	ctx := context.Background()
	calledAt := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	legacyPayload, err := json.Marshal(map[string]any{
		"queue_entry_id": "q1",
		"patient_id":     "p1",
		"called_at":      calledAt,
	})
	if err != nil {
		t.Fatalf("marshal legacy payload: %v", err)
	}
	legacy := store.PersistedEvent{
		StreamType:    "QueueEntry",
		StreamID:      "q1",
		StreamVersion: 1,
		EventType:     "PatientCalled",
		EventVersion:  1,
		Payload:       legacyPayload,
	}

	redacted, err := NewRedactedCodec()
	if err != nil {
		t.Fatalf("NewRedactedCodec: %v", err)
	}
	decodedRedacted, err := redacted.DecodeOne(ctx, legacy)
	if err != nil {
		t.Fatalf("redacted decode legacy event: %v", err)
	}
	redactedEvent, ok := decodedRedacted.(eventsv2.PatientCalled)
	if !ok {
		t.Fatalf("redacted decoded type = %T, want v2.PatientCalled", decodedRedacted)
	}
	if redactedEvent.QueueEntryID != "q1" || redactedEvent.PatientID != "p1" || !redactedEvent.CalledAt.Equal(calledAt) || redactedEvent.Priority != domain.QueuePriorityRoutine {
		t.Fatalf("unexpected redacted upcast event: %+v", redactedEvent)
	}

	full, err := NewEventCodec(nil, nil)
	if err != nil {
		t.Fatalf("NewEventCodec: %v", err)
	}
	decodedFull, err := full.DecodeOne(ctx, nil, legacy)
	if err != nil {
		t.Fatalf("full decode legacy event: %v", err)
	}
	fullEvent, ok := decodedFull.(eventsv2.PatientCalled)
	if !ok {
		t.Fatalf("full decoded type = %T, want v2.PatientCalled", decodedFull)
	}
	if fullEvent.QueueEntryID != "q1" || fullEvent.PatientID != "p1" || !fullEvent.CalledAt.Equal(calledAt) || fullEvent.Priority != domain.QueuePriorityRoutine {
		t.Fatalf("unexpected full upcast event: %+v", fullEvent)
	}
}

func TestPatientCalledV2EncodesWithPriority(t *testing.T) {
	ctx := context.Background()
	codec, err := NewEventCodec(nil, nil)
	if err != nil {
		t.Fatalf("NewEventCodec: %v", err)
	}
	calledAt := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	events, err := codec.Encode(ctx, nil, "QueueEntry", "q1", []any{eventsv2.PatientCalled{
		QueueEntryID: "q1",
		PatientID:    "p1",
		CalledAt:     calledAt,
		Priority:     domain.QueuePriorityUrgent,
	}})
	if err != nil {
		t.Fatalf("encode v2 event: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("encoded events = %d, want 1", len(events))
	}
	if events[0].EventType != "PatientCalled" || events[0].EventVersion != 2 {
		t.Fatalf("encoded event type/version = %s/v%d, want PatientCalled/v2", events[0].EventType, events[0].EventVersion)
	}
	decoded, err := codec.DecodeOne(ctx, nil, store.PersistedEvent{
		StreamType:    events[0].StreamType,
		StreamID:      events[0].StreamID,
		StreamVersion: 1,
		EventType:     events[0].EventType,
		EventVersion:  events[0].EventVersion,
		Payload:       events[0].Payload,
	})
	if err != nil {
		t.Fatalf("decode v2 event: %v", err)
	}
	ev, ok := decoded.(eventsv2.PatientCalled)
	if !ok || ev.Priority != domain.QueuePriorityUrgent {
		t.Fatalf("decoded v2 event = %#v, want urgent priority", decoded)
	}
}
