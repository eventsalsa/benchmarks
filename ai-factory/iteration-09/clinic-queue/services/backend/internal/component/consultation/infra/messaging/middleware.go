package messaging

import (
	"fmt"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
)

const PoisonTopic = "eventsalsa.poison"

func addRouterMiddleware(router *message.Router, publisher message.Publisher) error {
	poison, err := middleware.PoisonQueueWithFilter(publisher, PoisonTopic, func(err error) bool {
		return true
	})
	if err != nil {
		return fmt.Errorf("create poison queue middleware: %w", err)
	}
	retry := middleware.Retry{
		MaxRetries:      5,
		InitialInterval: 25 * time.Millisecond,
		MaxInterval:     500 * time.Millisecond,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			return !failure.IsPermanent(params.Err) && !command.IsRejected(params.Err)
		},
		Logger: watermill.NopLogger{},
	}
	router.AddMiddleware(poison, retry.Middleware, middleware.Recoverer)
	return nil
}
