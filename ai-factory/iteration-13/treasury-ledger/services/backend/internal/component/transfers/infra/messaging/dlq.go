package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

const redrivenFromHeader = "dlq_redriven_from"

// EnvelopeMeta captures the original topic and headers for faithful DLQ replay.
type EnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// NewWatermillRedriver returns a dlq.Redriver that replays messages over NATS JetStream.
func NewWatermillRedriver(pub message.Publisher) dlq.Redriver {
	return dlq.RedriverFunc(func(_ context.Context, entry dlq.Entry) error {
		var meta EnvelopeMeta
		if err := json.Unmarshal(entry.Metadata, &meta); err != nil {
			return fmt.Errorf("decode envelope metadata: %w", err)
		}
		if meta.Topic == "" {
			return errors.New("envelope metadata missing topic")
		}
		replayed := message.NewMessage(entry.OriginalID, entry.Payload)
		for k, v := range meta.Headers {
			replayed.Metadata.Set(k, v)
		}
		replayed.Metadata.Set(redrivenFromHeader, entry.ID.String())
		return pub.Publish(meta.Topic, replayed)
	})
}

// NewDLQ constructs the schema-qualified transfers DLQ client.
func NewDLQ(opts ...dlqpostgres.Option) (*dlqpostgres.DLQ, error) {
	base := []dlqpostgres.Option{
		dlqpostgres.WithEntriesTable("transfers.dlq_entries"),
		dlqpostgres.WithArchiveTable("transfers.dlq_archive"),
	}
	return dlqpostgres.New(append(base, opts...)...)
}
