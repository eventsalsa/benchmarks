package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"

	compliancesubscribers "example.com/treasury-ledger/internal/component/compliance/infra/subscribers"
	ledgersubscribers "example.com/treasury-ledger/internal/component/ledger/infra/subscribers"
	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
	transferssubscribers "example.com/treasury-ledger/internal/component/transfers/infra/subscribers"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
)

func registerRouterHandlers(router *message.Router, core *core, commandBus *command.Bus, cfg Config, hooks Hooks, middlewares []message.HandlerMiddleware, logger watermill.LoggerAdapter) error {
	notifierGateway := newNotifierGateway(cfg, hooks)

	notificationWorker := transferssubscribers.NewNotificationWorker(notifierGateway).WithContextHook(hooks.NotificationContextHook)
	notificationSubscriber, err := transfermessaging.NewTopicSubscriber(core.pool, "messaging", transfermessaging.TopicSettlementNotificationV1, "transfers.notification_worker", logger)
	if err != nil {
		return err
	}
	notificationHandler := router.AddConsumerHandler(
		"transfers_notification_worker",
		transfermessaging.TopicSettlementNotificationV1,
		notificationSubscriber,
		notificationWorker.HandleMessage,
	)
	notificationHandler.AddMiddleware(middlewares...)

	ledgerHandler := ledgersubscribers.NewTransferSettledHandler(commandBus, time.Now).WithContextHook(hooks.LedgerContextHook)
	ledgerSubscriber, err := transfermessaging.NewTopicSubscriber(core.pool, "messaging", transferspublic.TopicTransferSettledV1, "ledger.transfer_settled", logger)
	if err != nil {
		return err
	}
	ledgerConsumer := router.AddConsumerHandler(
		"ledger_transfer_settled",
		transferspublic.TopicTransferSettledV1,
		ledgerSubscriber,
		ledgerHandler.HandleMessage,
	)
	ledgerConsumer.AddMiddleware(middlewares...)

	complianceHandler := compliancesubscribers.NewSettlementV2Handler(commandBus, cfg.ComplianceReviewThresholds, time.Now).WithContextHook(hooks.ComplianceContextHook)
	complianceSubscriber, err := transfermessaging.NewTopicSubscriber(core.pool, "messaging", transferspublic.TopicTransferSettledV2, "compliance.transfer_settled", logger)
	if err != nil {
		return err
	}
	complianceConsumer := router.AddConsumerHandler(
		"compliance_transfer_settled",
		transferspublic.TopicTransferSettledV2,
		complianceSubscriber,
		complianceHandler.HandleMessage,
	)
	complianceConsumer.AddMiddleware(middlewares...)
	return nil
}
