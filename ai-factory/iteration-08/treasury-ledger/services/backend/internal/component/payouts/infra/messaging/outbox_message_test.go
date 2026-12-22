package messaging

import (
	"context"
	"testing"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
)

func TestNewOutboxCommandMessageStampsEnvelopeMetadata(t *testing.T) {
	t.Parallel()

	msg, err := NewOutboxCommandMessage(
		context.Background(),
		"PrepareBankSubmission",
		map[string]string{"payout_id": "payout-exp-1"},
		"trace-1",
		"event-1",
	)
	if err != nil {
		t.Fatalf("NewOutboxCommandMessage: %v", err)
	}
	if msg.UUID == "" {
		t.Fatal("message UUID is empty")
	}

	want := map[string]string{
		cqrsmessaging.MetaKind:        "command",
		cqrsmessaging.MetaScope:       "internal",
		cqrsmessaging.MetaType:        "PrepareBankSubmission",
		cqrsmessaging.MetaBC:          "payouts",
		cqrsmessaging.MetaContentType: "application/json",
		cqrsmessaging.MetaTraceID:     "trace-1",
		cqrsmessaging.MetaCausationID: "event-1",
		cqrsmessaging.MetaEventID:     "event-1",
		cqrsmessaging.MetaEncryption:  "none",
	}
	for key, wantValue := range want {
		if got := msg.Metadata.Get(key); got != wantValue {
			t.Errorf("metadata %s = %q, want %q", key, got, wantValue)
		}
	}
}
