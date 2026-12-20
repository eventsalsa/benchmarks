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

	expenseevents "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/events"
)

const (
	handlerName         = "ExpenseApprovedSubscriber"
	poisonQueueTopic    = "treasury.poison"
	routerCloseTimeout  = 5 * time.Second
	routerMaxRetries    = 3
	routerRetryInitial  = 10 * time.Millisecond
	routerRetryMax      = 200 * time.Millisecond
	routerRetryMultiply = 2.0
)

func NewRouter(
	publisher message.Publisher,
	subscriber message.Subscriber,
	handler message.NoPublishHandlerFunc,
) (*message.Router, error) {
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: routerCloseTimeout}, watermill.NopLogger{})
	if err != nil {
		return nil, err
	}
	poisonQueue, err := middleware.PoisonQueueWithFilter(publisher, poisonQueueTopic, shouldPoison)
	if err != nil {
		return nil, err
	}
	retry := middleware.Retry{
		MaxRetries:          routerMaxRetries,
		InitialInterval:     routerRetryInitial,
		MaxInterval:         routerRetryMax,
		Multiplier:          routerRetryMultiply,
		RandomizationFactor: 0.1,
		ShouldRetry:         shouldRetry,
		Logger:              watermill.NopLogger{},
	}
	router.AddMiddleware(poisonQueue, retry.Middleware, middleware.Recoverer)
	router.AddNoPublisherHandler(handlerName, expenseevents.TopicExpenseApprovedV2, subscriber, handler)
	return router, nil
}

func shouldRetry(params middleware.RetryParams) bool {
	if command.IsRejected(params.Err) {
		return false
	}
	return !failure.IsPermanent(params.Err)
}

func shouldPoison(err error) bool {
	if err == nil {
		return false
	}
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}
