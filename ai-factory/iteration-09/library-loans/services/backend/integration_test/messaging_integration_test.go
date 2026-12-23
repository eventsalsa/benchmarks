//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	lendingmessaging "example.com/library-lending/backend/internal/component/lending/infra/messaging"
	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
)

func TestMalformedPolicyMessageRoutesToPoisonQueue(t *testing.T) {
	app := newTestApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	poisonMessages, err := app.app.Broker().Subscribe(ctx, lendingmessaging.PoisonTopic)
	if err != nil {
		t.Fatalf("subscribe poison topic: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	badMessage := message.NewMessage(uuid.NewString(), []byte("{not-json"))
	badMessage.Metadata.Set(messaging.MetaType, "LoanCheckedOut")
	if err := app.app.Broker().Publish(reactors.InternalTopicLoanCheckedOut, badMessage); err != nil {
		t.Fatalf("publish malformed message: %v", err)
	}

	select {
	case poisoned := <-poisonMessages:
		if string(poisoned.Payload) != string(badMessage.Payload) {
			t.Fatalf("unexpected poison payload: got %q want %q", poisoned.Payload, badMessage.Payload)
		}
		if poisoned.Metadata.Get(messaging.MetaType) != "LoanCheckedOut" {
			t.Fatalf("poison message metadata not preserved: %v", poisoned.Metadata)
		}
	case <-ctx.Done():
		t.Fatal("malformed message was not routed to the poison queue")
	}
}
