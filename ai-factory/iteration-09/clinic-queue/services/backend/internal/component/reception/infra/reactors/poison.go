package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
)

const PoisonTopic = "eventsalsa.poison"

func NewPoisonHandler(publisher message.Publisher) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, persisted []store.PersistedEvent, cause error) error {
		for _, pe := range persisted {
			msg := message.NewMessage(watermill.NewUUID(), pe.Payload)
			msg.Metadata.Set("eventsalsa_poison_handler", handlerName)
			msg.Metadata.Set("eventsalsa_poison_event_id", pe.EventID.String())
			if cause != nil {
				msg.Metadata.Set("eventsalsa_poison_error", cause.Error())
			}
			if err := publisher.Publish(PoisonTopic, msg); err != nil {
				return fmt.Errorf("publish poison message: %w", err)
			}
		}
		return nil
	}
}
