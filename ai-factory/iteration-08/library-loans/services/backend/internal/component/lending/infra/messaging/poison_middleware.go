package messaging

import (
	"context"
	"errors"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
)

// PoisonTopic is the DLQ topic receiving undeliverable messages after decryption-protected failures.
const PoisonTopic = "eventsalsa.poison"

// NewPoisonQueueMiddleware routes exhausted or permanent failures to the poison topic as ciphertext.
func NewPoisonQueueMiddleware(publisher message.Publisher, topic string) (message.HandlerMiddleware, error) {
	if topic == "" {
		topic = PoisonTopic
	}
	return middleware.PoisonQueueWithFilter(publisher, topic, func(err error) bool {
		if err == nil {
			return false
		}
		return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	})
}
