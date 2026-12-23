package bootstrap

import (
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
)

const (
	maxDeliveryRetries = 4 // initial attempt plus four retries stays within the five-try delivery cap
)

type workerComponents struct {
	daemons []*consumer.Daemon
	router  *message.Router
}

func buildWorkerComponents(core *core, commandBus *command.Bus, cfg Config, hooks Hooks) (*workerComponents, error) {
	logger := watermill.NopLogger{}
	daemons, err := buildConsumerDaemons(core, cfg, hooks, logger)
	if err != nil {
		return nil, err
	}
	router, err := buildMessageRouter(core, commandBus, cfg, hooks, logger)
	if err != nil {
		return nil, err
	}
	return &workerComponents{daemons: daemons, router: router}, nil
}
