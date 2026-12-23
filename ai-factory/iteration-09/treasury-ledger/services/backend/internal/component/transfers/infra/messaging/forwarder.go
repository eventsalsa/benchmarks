package messaging

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewForwarder constructs the outbox forwarder wired into router.
//
// The relay handler deliberately receives only panic recovery: destination publish
// failures must leave the outbox row unacknowledged so at-least-once relay resumes,
// never moving the message into the payload-stripping dead-letter path.
func NewForwarder(router *message.Router, pool *pgxpool.Pool, publisherOut message.Publisher, logger watermill.LoggerAdapter) (*forwarder.Forwarder, error) {
	subscriberIn, err := NewOutboxSubscriber(pool, logger)
	if err != nil {
		return nil, err
	}
	return forwarder.NewForwarder(subscriberIn, publisherOut, logger, forwarder.Config{
		ForwarderTopic: OutboxForwarderTopic,
		HandlerName:    "transfers_outbox_forwarder",
		Router:         router,
		CloseTimeout:   5 * time.Second,
		Middlewares:    []message.HandlerMiddleware{middleware.Recoverer},
	})
}
