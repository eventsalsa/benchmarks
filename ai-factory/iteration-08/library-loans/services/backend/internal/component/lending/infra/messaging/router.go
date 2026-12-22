package messaging

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
)

// RouterConfig configures the inbound consumer router shared with the outbox forwarder.
type RouterConfig struct {
	Logger              watermill.LoggerAdapter
	PoisonPublisher     message.Publisher
	Subscriber          message.Subscriber
	HandlerFunc         message.NoPublishHandlerFunc
	Decryptor           EntityDecryptor
	HandlerName         string
	Topic               string
	PoisonTopic         string
	CloseTimeout        time.Duration
	ConsumerMiddlewares []message.HandlerMiddleware
}

// NewRouter creates the Watermill router with per-handler poison, retry, recoverer, and decrypt middleware.
func NewRouter(cfg RouterConfig) (*message.Router, error) {
	if cfg.Subscriber == nil {
		return nil, fmt.Errorf("consumer subscriber is required")
	}
	if cfg.HandlerFunc == nil {
		return nil, fmt.Errorf("consumer handler is required")
	}
	if cfg.Decryptor == nil {
		return nil, fmt.Errorf("consumer decryptor is required")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	closeTimeout := cfg.CloseTimeout
	if closeTimeout <= 0 {
		closeTimeout = 5 * time.Second
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: closeTimeout}, logger)
	if err != nil {
		return nil, fmt.Errorf("create watermill router: %w", err)
	}
	handlerName := cfg.HandlerName
	if handlerName == "" {
		handlerName = "lending.loan_returned_late.subscriber"
	}
	handler := router.AddConsumerHandler(handlerName, cfg.Topic, cfg.Subscriber, cfg.HandlerFunc)

	poisonQueue, err := NewPoisonQueueMiddleware(cfg.PoisonPublisher, cfg.PoisonTopic)
	if err != nil {
		return nil, fmt.Errorf("create poison queue middleware: %w", err)
	}
	handler.AddMiddleware(
		poisonQueue,
		NewRetryMiddleware(logger),
		middleware.Recoverer,
		NewDecryptMiddleware(cfg.Decryptor),
	)
	if len(cfg.ConsumerMiddlewares) > 0 {
		handler.AddMiddleware(cfg.ConsumerMiddlewares...)
	}
	return router, nil
}
