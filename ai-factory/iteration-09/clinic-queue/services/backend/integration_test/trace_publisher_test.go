//go:build integration

package integration_test

import (
	"testing"

	"eventsalsa.dev/choreo"
	"github.com/ThreeDotsLabs/watermill/message"
)

type countingPublisher struct {
	calls    int
	messages int
}

func (p *countingPublisher) Publish(_ string, messages ...*message.Message) error {
	p.calls++
	p.messages += len(messages)
	return nil
}

func (p *countingPublisher) Close() error {
	return nil
}

func TestTracePublisherPublishesUntraceableMessagesOnce(t *testing.T) {
	inner := &countingPublisher{}
	publisher := &tracePublisher{inner: inner, rec: choreo.NewRecorder()}
	messages := []*message.Message{
		message.NewMessage("raw-1", []byte("one")),
		message.NewMessage("raw-2", []byte("two")),
	}
	if err := publisher.Publish("reception.integration.patient_registered.v1", messages...); err != nil {
		t.Fatalf("publish raw messages: %v", err)
	}
	if inner.calls != 1 || inner.messages != len(messages) {
		t.Fatalf("trace publisher published raw messages calls=%d messages=%d, want 1/%d", inner.calls, inner.messages, len(messages))
	}
}
