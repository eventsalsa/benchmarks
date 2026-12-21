package messaging

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/cqrs/command"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/subscribers"
	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

type HandlerWrapper func(handlerName, topic string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc

func NewRouter(logger watermill.LoggerAdapter, publisher message.Publisher) (*message.Router, error) {
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	poisonQueue, err := middleware.PoisonQueueWithFilter(publisher, publicevents.TopicDLQ, shouldRouteToPoison)
	if err != nil {
		return nil, err
	}
	retry := middleware.Retry{
		MaxRetries:          3,
		InitialInterval:     50 * time.Millisecond,
		MaxInterval:         500 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.2,
		MaxElapsedTime:      2 * time.Second,
		ShouldRetry: func(params middleware.RetryParams) bool {
			return !command.IsRejected(params.Err) && !subscribers.IsPermanent(params.Err)
		},
		Logger: logger,
	}
	router.AddMiddleware(
		poisonQueue,
		retry.Middleware,
		middleware.Recoverer,
	)
	return router, nil
}

func shouldRouteToPoison(err error) bool {
	return command.IsRejected(err) || subscribers.IsPermanent(err)
}

func WrapHandler(
	handlerName string,
	topic string,
	handler message.NoPublishHandlerFunc,
	wrappers []HandlerWrapper,
) message.NoPublishHandlerFunc {
	for i := len(wrappers) - 1; i >= 0; i-- {
		handler = wrappers[i](handlerName, topic, handler)
	}
	return handler
}
