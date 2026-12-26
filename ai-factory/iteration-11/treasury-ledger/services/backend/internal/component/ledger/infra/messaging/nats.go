package messaging

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/nats-io/nats.go"
)

const (
	// StreamName is the NATS JetStream stream for treasury integration events.
	StreamName = "TREASURY_EVENTS"
	// StreamSubjects captures all versioned published contracts from transfers.
	StreamSubjects = "transfers.integration.>"
	// PoisonSubject is the durable DLQ subject for failed contract messages.
	PoisonSubject = "eventsalsa.poison"
)

// EnsureJetStream creates or verifies the TREASURY_EVENTS and TREASURY_POISON JetStream streams.
func EnsureJetStream(nc *nats.Conn) (nats.JetStreamContext, error) {
	js, err := nc.JetStream()
	if err != nil {
		return nil, fmt.Errorf("init jetstream context: %w", err)
	}
	if _, err := js.StreamInfo(StreamName); err != nil {
		if _, err := js.AddStream(&nats.StreamConfig{
			Name:     StreamName,
			Subjects: []string{StreamSubjects},
			Storage:  nats.FileStorage,
		}); err != nil {
			return nil, fmt.Errorf("add stream %s: %w", StreamName, err)
		}
	}
	if _, err := js.StreamInfo("TREASURY_POISON"); err != nil {
		if _, err := js.AddStream(&nats.StreamConfig{
			Name:     "TREASURY_POISON",
			Subjects: []string{PoisonSubject},
			Storage:  nats.FileStorage,
		}); err != nil {
			return nil, fmt.Errorf("add poison stream: %w", err)
		}
	}
	return js, nil
}

// NewPublisher creates a NATS JetStream Watermill publisher.
func NewPublisher(natsURL string, logger watermill.LoggerAdapter) (*wmNats.Publisher, error) {
	return wmNats.NewPublisher(wmNats.PublisherConfig{
		URL:         natsURL,
		Marshaler:   &wmNats.GobMarshaler{},
		JetStream:   wmNats.JetStreamConfig{AutoProvision: false},
		NatsOptions: []nats.Option{nats.RetryOnFailedConnect(true), nats.Timeout(5 * time.Second)},
	}, logger)
}

// NewSubscriber creates a durable NATS JetStream Watermill subscriber.
func NewSubscriber(ctx context.Context, natsURL, durableName string, logger watermill.LoggerAdapter) (*wmNats.Subscriber, error) {
	_ = ctx
	return wmNats.NewSubscriber(wmNats.SubscriberConfig{
		URL:         natsURL,
		Unmarshaler: &wmNats.GobMarshaler{},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision:    false,
			DurablePrefix:    durableName,
			TrackMsgID:       true,
			AckAsync:         false,
			SubscribeOptions: []nats.SubOpt{nats.BindStream(StreamName), nats.DeliverAll(), nats.ManualAck(), nats.AckWait(15 * time.Second)},
		},
		NatsOptions: []nats.Option{nats.RetryOnFailedConnect(true), nats.Timeout(5 * time.Second)},
	}, logger)
}
