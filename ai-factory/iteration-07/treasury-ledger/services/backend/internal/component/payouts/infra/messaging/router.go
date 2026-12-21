package messaging

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	eventspb "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/events"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/subscribers"
)

const (
	// TopicPayoutsDLQ is the poison queue topic for exhausted payout messages.
	TopicPayoutsDLQ = "payouts.dlq"
	// ConsumerName is the Watermill handler name for the ExpenseApproved subscriber.
	ConsumerName = "expense-approved-v2"
)

// SubscriberHandler processes one decoded Watermill message.
type SubscriberHandler func(ctx context.Context, msg *message.Message) error

// RouterConfig configures the payouts Watermill router.
type RouterConfig struct {
	Publisher  message.Publisher
	Subscriber message.Subscriber
	Handler    SubscriberHandler
}

// NewTransport constructs the in-process GoChannel transport shared by publisher and subscriber.
func NewTransport() *gochannel.GoChannel {
	return gochannel.NewGoChannel(gochannel.Config{Persistent: true}, watermill.NopLogger{})
}

// NewRouter builds the payouts Watermill router with poison queue, bounded retry, and recoverer.
func NewRouter(cfg RouterConfig) (*message.Router, error) {
	router, err := message.NewRouter(message.RouterConfig{}, watermill.NopLogger{})
	if err != nil {
		return nil, err
	}

	poison, err := middleware.PoisonQueueWithFilter(cfg.Publisher, TopicPayoutsDLQ, func(err error) bool {
		return err != nil
	})
	if err != nil {
		return nil, err
	}

	retry := middleware.Retry{
		MaxRetries:      2,
		InitialInterval: 10 * time.Millisecond,
		MaxInterval:     100 * time.Millisecond,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if errors.Is(params.Err, subscribers.ErrPermanentMessage) {
				return false
			}
			return !command.IsRejected(params.Err)
		},
	}

	router.AddMiddleware(
		poison,
		retry.Middleware,
		middleware.Recoverer,
	)

	router.AddConsumerHandler(ConsumerName, eventspb.TopicExpenseApprovedV2, cfg.Subscriber, func(msg *message.Message) error {
		return cfg.Handler(msg.Context(), msg)
	})
	return router, nil
}
