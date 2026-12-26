package messaging

import (
	"errors"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/nats-io/nats.go"
)

const (
	// TreasuryStreamName is the NATS JetStream stream storing all treasury topics.
	TreasuryStreamName = "TREASURY"
)

func ensureTreasuryStream(url string) error {
	nc, err := nats.Connect(url, nats.RetryOnFailedConnect(true), nats.MaxReconnects(10), nats.ReconnectWait(500*time.Millisecond))
	if err != nil {
		return fmt.Errorf("connect NATS for stream setup: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("init JetStream context: %w", err)
	}
	_, err = js.StreamInfo(TreasuryStreamName)
	if err == nil {
		return nil
	}
	if !errors.Is(err, nats.ErrStreamNotFound) {
		return fmt.Errorf("query JetStream stream %s: %w", TreasuryStreamName, err)
	}
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     TreasuryStreamName,
		Subjects: []string{"transfers.>", "eventsalsa.>"},
	})
	if err != nil && !errors.Is(err, nats.ErrStreamNameAlreadyInUse) {
		return fmt.Errorf("create JetStream stream %s: %w", TreasuryStreamName, err)
	}
	return nil
}

// NewNATSPublisher creates a Watermill NATS JetStream publisher.
func NewNATSPublisher(url string, logger watermill.LoggerAdapter) (*wmNats.Publisher, error) {
	if err := ensureTreasuryStream(url); err != nil {
		return nil, err
	}
	pub, err := wmNats.NewPublisher(wmNats.PublisherConfig{
		URL:         url,
		NatsOptions: []nats.Option{nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1), nats.ReconnectWait(500 * time.Millisecond)},
		Marshaler:   &wmNats.NATSMarshaler{},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision: false,
		},
	}, logger)
	if err != nil {
		return nil, fmt.Errorf("create NATS publisher: %w", err)
	}
	return pub, nil
}

// NewNATSSubscriber creates a Watermill NATS JetStream subscriber with a durable queue group.
func NewNATSSubscriber(url, queueGroup string, logger watermill.LoggerAdapter) (*wmNats.Subscriber, error) {
	if err := ensureTreasuryStream(url); err != nil {
		return nil, err
	}
	sub, err := wmNats.NewSubscriber(wmNats.SubscriberConfig{
		URL:              url,
		QueueGroupPrefix: queueGroup,
		NatsOptions:      []nats.Option{nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1), nats.ReconnectWait(500 * time.Millisecond)},
		Unmarshaler:      &wmNats.NATSMarshaler{},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision: false,
			DurablePrefix: queueGroup,
		},
	}, logger)
	if err != nil {
		return nil, fmt.Errorf("create NATS subscriber: %w", err)
	}
	return sub, nil
}
