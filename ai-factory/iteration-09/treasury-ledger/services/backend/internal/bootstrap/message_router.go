package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"

	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
)

func buildMessageRouter(core *core, commandBus *command.Bus, cfg Config, hooks Hooks, logger watermill.LoggerAdapter) (*message.Router, error) {
	topicPublisher, err := transfermessaging.NewTopicPublisher(core.pool, "messaging", logger)
	if err != nil {
		return nil, err
	}
	if hooks.TopicPublisher != nil {
		topicPublisher = hooks.TopicPublisher(topicPublisher)
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	middlewares, err := buildRouterMiddlewares(topicPublisher, logger)
	if err != nil {
		return nil, err
	}
	if err := registerRouterHandlers(router, core, commandBus, cfg, hooks, middlewares, logger); err != nil {
		return nil, err
	}
	if err := registerOutboxForwarder(router, core, topicPublisher, logger); err != nil {
		return nil, err
	}
	return router, nil
}
