package messaging

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/cqrs/command"
)

// NewRetryMiddleware returns a bounded retry policy that never retries rejections or permanent failures.
func NewRetryMiddleware(logger watermill.LoggerAdapter) message.HandlerMiddleware {
	retry := middleware.Retry{
		MaxRetries:          3,
		InitialInterval:     10 * time.Millisecond,
		MaxInterval:         100 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.5,
		Logger:              logger,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if params.Err == nil {
				return false
			}
			if command.IsRejected(params.Err) || IsPermanent(params.Err) {
				return false
			}
			if errors.Is(params.Err, context.Canceled) || errors.Is(params.Err, context.DeadlineExceeded) {
				return false
			}
			return true
		},
	}
	return retry.Middleware
}
