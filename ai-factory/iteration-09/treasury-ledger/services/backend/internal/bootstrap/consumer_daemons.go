package bootstrap

import (
	"eventsalsa.dev/consumer"
	"github.com/ThreeDotsLabs/watermill"

	transfersreactors "example.com/treasury-ledger/internal/component/transfers/infra/reactors"
)

func buildConsumerDaemons(core *core, cfg Config, hooks Hooks, logger watermill.LoggerAdapter) ([]*consumer.Daemon, error) {
	paymentGateway := newPaymentGateway(cfg, hooks)

	submissionPoisonHandler := transfersreactors.NewPoisonHandler(core.pool, "TransferCreated")
	settlementPoisonHandler := transfersreactors.NewPoisonHandler(core.pool, "TransferSettled")
	submissionReactor := consumer.Reactor(transfersreactors.NewProviderSubmissionReactor(core.transferStores.Codec, paymentGateway, core.pool))
	if hooks.ProviderSubmissionReactor != nil {
		submissionReactor = hooks.ProviderSubmissionReactor(submissionReactor)
	}
	settlementReactor := consumer.TxReactor(transfersreactors.NewSettlementFanoutReactor(core.transferStores.Codec, logger))
	if hooks.SettlementFanoutReactor != nil {
		settlementReactor = hooks.SettlementFanoutReactor(settlementReactor)
	}

	submissionRegistry := consumer.NewRegistry()
	if err := submissionRegistry.AddReactor(submissionReactor,
		consumer.OnEventTypes("TransferCreated"),
		consumer.WithMaxRetries(maxDeliveryRetries),
		consumer.WithFailurePolicy(consumer.FailurePolicyRetry),
		consumer.WithPoisonHandler(submissionPoisonHandler),
	); err != nil {
		return nil, err
	}
	settlementRegistry := consumer.NewRegistry()
	if err := settlementRegistry.AddTxReactor(settlementReactor,
		consumer.OnEventTypes("TransferSettled"),
		consumer.WithMaxRetries(maxDeliveryRetries),
		consumer.WithFailurePolicy(consumer.FailurePolicyRetry),
		consumer.WithPoisonHandler(settlementPoisonHandler),
	); err != nil {
		return nil, err
	}
	submissionDaemon := newConsumerDaemon(core.pool, core.transferRaw, submissionRegistry, "transfers.consumer_submission")
	settlementDaemon := newConsumerDaemon(core.pool, core.transferRaw, settlementRegistry, "transfers.consumer_settlement")
	return []*consumer.Daemon{submissionDaemon, settlementDaemon}, nil
}
