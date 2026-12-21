package messaging

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/cqrs/command"

	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// NewRouter constructs the shared Watermill router with outermost poison
// queue, bounded retry, and panic recovery middleware.
func NewRouter(broker message.Publisher, logger watermill.LoggerAdapter) (*message.Router, error) {
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	poison, err := middleware.PoisonQueueWithFilter(broker, publiceventsv1.TopicDLQ, func(handlerErr error) bool {
		return command.IsRejected(handlerErr) || errors.Is(handlerErr, ErrPermanentMessage)
	})
	if err != nil {
		return nil, err
	}
	retry := middleware.Retry{
		MaxRetries:          3,
		InitialInterval:     20 * time.Millisecond,
		MaxInterval:         200 * time.Millisecond,
		Multiplier:          2,
		MaxElapsedTime:      2 * time.Second,
		RandomizationFactor: 0.2,
		Logger:              logger,
		ShouldRetry: func(params middleware.RetryParams) bool {
			return !command.IsRejected(params.Err) && !errors.Is(params.Err, ErrPermanentMessage)
		},
	}
	router.AddMiddleware(poison, retry.Middleware, middleware.Recoverer)
	return router, nil
}
