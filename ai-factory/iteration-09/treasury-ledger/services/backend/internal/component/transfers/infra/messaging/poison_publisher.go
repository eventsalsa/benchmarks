package messaging

import "github.com/ThreeDotsLabs/watermill/message"

// NewMetadataOnlyPublisher wraps a publisher so dead-letter messages keep envelope
// metadata and identifiers while dropping their payloads.
func NewMetadataOnlyPublisher(publisher message.Publisher) message.Publisher {
	return metadataOnlyPublisher{inner: publisher}
}

type metadataOnlyPublisher struct {
	inner message.Publisher
}

// Publish sends cloned messages with metadata preserved and payloads cleared.
func (p metadataOnlyPublisher) Publish(topic string, messages ...*message.Message) error {
	sanitized := make([]*message.Message, len(messages))
	for i, msg := range messages {
		clone := message.NewMessage(msg.UUID, nil)
		for key, value := range msg.Metadata {
			clone.Metadata.Set(key, value)
		}
		sanitized[i] = clone
	}
	return p.inner.Publish(topic, sanitized...)
}

// Close closes the underlying publisher.
func (p metadataOnlyPublisher) Close() error {
	return p.inner.Close()
}
