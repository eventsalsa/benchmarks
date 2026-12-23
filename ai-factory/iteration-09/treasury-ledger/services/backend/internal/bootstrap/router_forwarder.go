package bootstrap

import (
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"

	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
)

func registerOutboxForwarder(router *message.Router, core *core, topicPublisher message.Publisher, logger watermill.LoggerAdapter) error {
	_, err := transfermessaging.NewForwarder(router, core.pool, topicPublisher, logger)
	return err
}
