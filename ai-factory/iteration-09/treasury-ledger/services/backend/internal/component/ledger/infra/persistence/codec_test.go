package persistence

import (
	"context"
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/store"
	"uuid"

	v1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
)

func TestEventCodecDecodeVersionHandling(t *testing.T) {
	codec, err := NewEventCodec()
	if err != nil {
		t.Fatalf("NewEventCodec: %v", err)
	}
	settledAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	postedAt := settledAt.Add(time.Second)
	stored, err := ToSettlementPostedV1(StreamTypeJournalEntry, "transfer-1", v1.SettlementPosted{
		TransferID:      "transfer-1",
		DebitAccountID:  "customer_funds:customer-1",
		CreditAccountID: "settlement_clearing:USD",
		AmountMinor:     2500,
		Currency:        "USD",
		SettledAt:       settledAt,
		PostedAt:        postedAt,
	})
	if err != nil {
		t.Fatalf("ToSettlementPostedV1: %v", err)
	}
	persisted := store.PersistedEvent{
		CreatedAt:      time.Now().UTC(),
		StreamType:     stored.StreamType,
		StreamID:       stored.StreamID,
		StreamVersion:  1,
		GlobalPosition: 1,
		EventID:        uuid.New(),
		EventType:      stored.EventType,
		EventVersion:   stored.EventVersion,
		Payload:        stored.Payload,
		Metadata:       stored.Metadata,
	}

	decoded, err := codec.Decode(context.Background(), nil, []store.PersistedEvent{persisted})
	if err != nil {
		t.Fatalf("Decode v1: %v", err)
	}
	if len(decoded) != 1 {
		t.Fatalf("decoded count = %d, want 1", len(decoded))
	}
	event, ok := decoded[0].(v1.SettlementPosted)
	if !ok {
		t.Fatalf("decoded type = %T, want %T", decoded[0], v1.SettlementPosted{})
	}
	if event.TransferID != "transfer-1" || event.AmountMinor != 2500 || event.Currency != "USD" {
		t.Fatalf("unexpected decoded event: %+v", event)
	}

	unknownVersion := persisted
	unknownVersion.EventVersion = 2
	if _, err := codec.Decode(context.Background(), nil, []store.PersistedEvent{unknownVersion}); !errors.Is(err, store.ErrUnknownEvent) {
		t.Fatalf("Decode v2 error = %v, want ErrUnknownEvent", err)
	}

	unknownType := persisted
	unknownType.EventType = "JournalEntryReversed"
	if _, err := codec.Decode(context.Background(), nil, []store.PersistedEvent{unknownType}); !errors.Is(err, store.ErrUnknownEvent) {
		t.Fatalf("Decode unknown type error = %v, want ErrUnknownEvent", err)
	}
}
