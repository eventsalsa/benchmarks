package messaging

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
)

const DLQTopic = "clinic.dlq.v1"

func NewRouter(
	publisher message.Publisher,
	subscriber message.Subscriber,
	handlerName, subscribeTopic string,
	handler message.NoPublishHandlerFunc,
) (*message.Router, error) {
	router, err := message.NewRouter(message.RouterConfig{}, watermill.NopLogger{})
	if err != nil {
		return nil, err
	}

	poisonMiddleware, err := middleware.PoisonQueueWithFilter(
		publisher,
		DLQTopic,
		func(err error) bool { return err != nil },
	)
	if err != nil {
		return nil, err
	}

	retryMiddleware := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 25 * time.Millisecond,
		MaxInterval:     250 * time.Millisecond,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if command.IsRejected(params.Err) {
				return false
			}
			return !failure.IsPermanent(params.Err)
		},
		Logger: watermill.NopLogger{},
	}.Middleware

	router.AddMiddleware(poisonMiddleware, retryMiddleware, middleware.Recoverer)
	router.AddConsumerHandler(handlerName, subscribeTopic, subscriber, handler)
	return router, nil
}
