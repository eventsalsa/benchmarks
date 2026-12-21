// Package messaging builds the Watermill Router with retry and poison-queue
// middleware for consultation inbound subscribers.
package messaging

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
)

// DLQTopicSuffix is appended to a source topic to form its dead-letter topic.
const DLQTopicSuffix = ".dlq"

// HandlerWrapper optionally decorates a subscriber handler (used by tests to
// instrument inbound ACL tracing without adding tracing imports to production).
type HandlerWrapper func(bc, name string, inner func(*message.Message) error) func(*message.Message) error

// RouterConfig configures the consultation Watermill Router builder.
type RouterConfig struct {
	Publisher   message.Publisher
	Subscriber  message.Subscriber
	Logger      watermill.LoggerAdapter
	Topic       string
	HandlerName string
	Handler     func(*message.Message) error
	Wrap        HandlerWrapper
}

// NewRouter builds a router with outermost-first middleware:
// PoisonQueueWithFilter -> Retry(max 3) -> Recoverer.
func NewRouter(cfg RouterConfig) (*message.Router, error) {
	if cfg.Publisher == nil || cfg.Subscriber == nil || cfg.Handler == nil {
		panic("consultation messaging: publisher, subscriber, and handler are required")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	router, err := message.NewRouter(message.RouterConfig{}, logger)
	if err != nil {
		return nil, err
	}
	poison, err := middleware.PoisonQueueWithFilter(
		cfg.Publisher,
		cfg.Topic+DLQTopicSuffix,
		func(err error) bool { return err != nil },
	)
	if err != nil {
		return nil, err
	}
	retry := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 10 * time.Millisecond,
		MaxInterval:     200 * time.Millisecond,
		Multiplier:      2,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if command.IsRejected(params.Err) {
				return false
			}
			if failure.IsPermanent(params.Err) {
				return false
			}
			return true
		},
	}
	router.AddMiddleware(poison, retry.Middleware, middleware.Recoverer)

	handler := cfg.Handler
	if cfg.Wrap != nil {
		handler = cfg.Wrap("consultation", cfg.HandlerName, handler)
	}
	router.AddConsumerHandler(cfg.HandlerName, cfg.Topic, cfg.Subscriber, handler)
	return router, nil
}
