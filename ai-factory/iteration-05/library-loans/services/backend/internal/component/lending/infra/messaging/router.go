package messaging

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/cqrs/command"

	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// ErrPermanent marks permanent decode or contract failures that must not be retried.
var ErrPermanent = errors.New("lending.messaging: permanent message failure")

// Broker combines Watermill publisher and subscriber capabilities.
type Broker interface {
	message.Publisher
	message.Subscriber
}

// NewRouter builds the Watermill router with PoisonQueue -> Retry -> Recoverer outer-to-inner.
func NewRouter(
	broker Broker,
	logger watermill.LoggerAdapter,
	handlerName string,
	topic string,
	handler message.NoPublishHandlerFunc,
	extraMiddlewares ...message.HandlerMiddleware,
) (*message.Router, error) {
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}

	poisonQueue, err := middleware.PoisonQueueWithFilter(
		broker,
		publiceventsv1.TopicDLQV1,
		func(err error) bool {
			return errors.Is(err, ErrPermanent) || command.IsRejected(err)
		},
	)
	if err != nil {
		return nil, err
	}

	retry := middleware.Retry{
		MaxRetries:          3,
		InitialInterval:     20 * time.Millisecond,
		MaxInterval:         200 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			return !command.IsRejected(params.Err) && !errors.Is(params.Err, ErrPermanent)
		},
		Logger: logger,
	}

	router.AddMiddleware(poisonQueue, retry.Middleware, middleware.Recoverer)
	if len(extraMiddlewares) > 0 {
		router.AddMiddleware(extraMiddlewares...)
	}
	router.AddConsumerHandler(handlerName, topic, broker, handler)
	return router, nil
}
