// Package messaging configures the Watermill router, retry policy, and poison queue for payouts.
package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
)

const (
	handlerName      = "expense-approved-subscriber"
	maxRetries       = 3
	initialRetryWait = 25 * time.Millisecond
	maxRetryWait     = 200 * time.Millisecond
	retryMultiplier  = 2.0
)

// RouterConfig wires the shared Watermill router middleware and inbound ACL handler.
type RouterConfig struct {
	Publisher   message.Publisher
	Subscriber  message.Subscriber
	Topic       string
	DLQTopic    string
	HandlerName string
	Handler     message.NoPublishHandlerFunc
}

// NewRouter builds a router ordered PoisonQueueWithFilter -> Retry -> Recoverer.
func NewRouter(cfg RouterConfig) (*message.Router, error) {
	if cfg.Publisher == nil {
		return nil, errors.New("messaging: publisher cannot be nil")
	}
	if cfg.Subscriber == nil {
		return nil, errors.New("messaging: subscriber cannot be nil")
	}
	if strings.TrimSpace(cfg.Topic) == "" {
		return nil, errors.New("messaging: topic cannot be blank")
	}
	if strings.TrimSpace(cfg.DLQTopic) == "" {
		return nil, errors.New("messaging: DLQ topic cannot be blank")
	}
	if cfg.Handler == nil {
		return nil, errors.New("messaging: handler cannot be nil")
	}
	handlerName := strings.TrimSpace(cfg.HandlerName)
	if handlerName == "" {
		handlerName = "expense-approved-subscriber"
	}

	router, err := message.NewRouter(message.RouterConfig{}, watermill.NopLogger{})
	if err != nil {
		return nil, fmt.Errorf("messaging: create router: %w", err)
	}

	poison, err := middleware.PoisonQueueWithFilter(cfg.Publisher, cfg.DLQTopic, Poisonable)
	if err != nil {
		return nil, fmt.Errorf("messaging: create poison queue: %w", err)
	}
	retry := middleware.Retry{
		MaxRetries:          maxRetries,
		InitialInterval:     initialRetryWait,
		MaxInterval:         maxRetryWait,
		Multiplier:          retryMultiplier,
		RandomizationFactor: 0.2,
		Logger:              watermill.NopLogger{},
		ShouldRetry: func(params middleware.RetryParams) bool {
			if command.IsRejected(params.Err) {
				return false
			}
			return !failure.IsPermanent(params.Err)
		},
	}

	// First added middleware executes outermost: PoisonQueue -> Retry -> Recoverer.
	router.AddMiddleware(poison, retry.Middleware, middleware.Recoverer)
	router.AddConsumerHandler(handlerName, cfg.Topic, cfg.Subscriber, cfg.Handler)
	return router, nil
}

// Poisonable reports whether an error after retries should be routed to the DLQ.
func Poisonable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return true
}
