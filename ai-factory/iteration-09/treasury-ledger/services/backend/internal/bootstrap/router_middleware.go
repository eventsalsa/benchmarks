package bootstrap

import (
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
)

func buildRouterMiddlewares(publisher message.Publisher, logger watermill.LoggerAdapter) ([]message.HandlerMiddleware, error) {
	// PoisonQueue wraps Retry, so it only observes errors after retries are exhausted
	// or when the retry predicate declines to retry a permanent failure.
	poisonPublisher := transfermessaging.NewMetadataOnlyPublisher(publisher)
	poisonMiddleware, err := middleware.PoisonQueueWithFilter(poisonPublisher, transfermessaging.PoisonTopic, func(err error) bool {
		return err != nil
	})
	if err != nil {
		return nil, err
	}
	retryMiddleware := middleware.Retry{
		MaxRetries:      maxDeliveryRetries,
		InitialInterval: 10 * time.Millisecond,
		MaxInterval:     200 * time.Millisecond,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			return !failure.IsPermanent(params.Err) && !command.IsRejected(params.Err)
		},
		Logger: logger,
	}.Middleware
	return []message.HandlerMiddleware{poisonMiddleware, retryMiddleware, middleware.Recoverer}, nil
}
