// Package messaging provides Watermill publisher adapters for reception's
// outbox-free relay.
package messaging

import (
	"context"

	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
)

// BrokerPublisher renders broker messages from raw payloads and metadata,
// preserving the publication context for tracing decorators.
type BrokerPublisher struct {
	pub message.Publisher
}

// NewBrokerPublisher constructs a Watermill-backed publisher adapter.
func NewBrokerPublisher(pub message.Publisher) *BrokerPublisher {
	if pub == nil {
		panic("reception messaging: publisher is required")
	}
	return &BrokerPublisher{pub: pub}
}

// Publish sends payload to topic with metadata on a fresh Watermill message.
func (p *BrokerPublisher) Publish(
	ctx context.Context,
	topic string,
	payload []byte,
	metadata map[string]string,
) error {
	msg := message.NewMessageWithContext(ctx, uuid.New().String(), payload)
	for key, value := range metadata {
		msg.Metadata.Set(key, value)
	}
	return p.pub.Publish(topic, msg)
}
