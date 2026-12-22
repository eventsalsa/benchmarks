package messaging

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
)

// NewRouter constructs the payouts command router.
func NewRouter(logger watermill.LoggerAdapter) (*message.Router, error) {
	return message.NewRouter(message.RouterConfig{CloseTimeout: 30 * time.Second}, logger)
}

// HandlerMiddlewares returns the per-handler chain ordered
// PoisonQueueWithFilter -> Retry -> Recoverer.
func HandlerMiddlewares(poisonPublisher message.Publisher) ([]message.HandlerMiddleware, error) {
	poison, err := middleware.PoisonQueueWithFilter(poisonPublisher, TopicPoison, poisonFilter)
	if err != nil {
		return nil, err
	}
	retry := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 100 * time.Millisecond,
		MaxInterval:     5 * time.Second,
		Multiplier:      2,
		ShouldRetry:     shouldRetry,
	}
	return []message.HandlerMiddleware{poison, retry.Middleware, middleware.Recoverer}, nil
}

// AddConsumerHandler registers a router handler and attaches the shared per-handler middlewares.
func AddConsumerHandler(
	router *message.Router,
	name string,
	topic string,
	subscriber message.Subscriber,
	poisonPublisher message.Publisher,
	handler message.NoPublishHandlerFunc,
) (*message.Handler, error) {
	registered := router.AddConsumerHandler(name, topic, subscriber, handler)
	middlewares, err := HandlerMiddlewares(poisonPublisher)
	if err != nil {
		return nil, err
	}
	registered.AddMiddleware(middlewares...)
	return registered, nil
}

func shouldRetry(params middleware.RetryParams) bool {
	if command.IsRejected(params.Err) || failure.IsPermanent(params.Err) {
		return false
	}
	if errors.Is(params.Err, context.Canceled) || errors.Is(params.Err, context.DeadlineExceeded) {
		return false
	}
	return true
}

func poisonFilter(err error) bool {
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}
