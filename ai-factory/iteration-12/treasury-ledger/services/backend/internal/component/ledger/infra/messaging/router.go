package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/nats-io/nats.go"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"

	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

const (
	// TopicPoison is the durable dead-letter subject for unrecoverable broker messages.
	TopicPoison = "treasury.poison.v1"
)

// NewRouter creates a Watermill router subscribing to TransferSettled with
// PoisonQueueWithFilter -> Retry -> Recoverer -> Handler middleware ordering.
func NewRouter(
	natsURL string,
	poisonPub message.Publisher,
	handlerFunc message.NoPublishHandlerFunc,
	logger watermill.LoggerAdapter,
) (*message.Router, error) {
	sub, err := wmNats.NewSubscriber(wmNats.SubscriberConfig{
		URL:         natsURL,
		Unmarshaler: &wmNats.NATSMarshaler{},
		NatsOptions: []nats.Option{nats.Timeout(5 * time.Second)},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision: false,
			DurablePrefix: "ledger-settlement-policy",
			TrackMsgID:    true,
		},
	}, logger)
	if err != nil {
		return nil, fmt.Errorf("create nats subscriber: %w", err)
	}

	router, err := message.NewRouter(message.RouterConfig{}, logger)
	if err != nil {
		_ = sub.Close()
		return nil, fmt.Errorf("create watermill router: %w", err)
	}

	poisonMW, err := middleware.PoisonQueueWithFilter(poisonPub, TopicPoison, func(err error) bool {
		return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	})
	if err != nil {
		_ = sub.Close()
		return nil, fmt.Errorf("create poison middleware: %w", err)
	}

	retryMW := middleware.Retry{
		MaxRetries:      5,
		InitialInterval: 100 * time.Millisecond,
		MaxInterval:     2 * time.Second,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			err := params.Err
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return false
			}
			if failure.IsPermanent(err) || command.IsRejected(err) {
				return false
			}
			return true
		},
	}

	h := router.AddConsumerHandler(
		"ledger.settlement_policy",
		transferseventsv1.TopicTransferSettled,
		sub,
		handlerFunc,
	)
	h.AddMiddleware(
		poisonMW,
		retryMW.Middleware,
		middleware.Recoverer,
	)
	return router, nil
}
