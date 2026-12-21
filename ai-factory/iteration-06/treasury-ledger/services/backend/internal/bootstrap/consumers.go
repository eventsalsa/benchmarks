package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"eventsalsa.dev/consumer"

	expensespersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	payoutsgateways "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/gateways"
	payoutspersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
	payoutsprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/projections"
	payoutsreactors "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/reactors"
)

const (
	consumerMaxRetries = 3
	gatewayHTTPTimeout = 2 * time.Second
)

func (a *App) initConsumers(ctx context.Context, cfg Config, relay consumer.Reactor) error {
	var ledgerProjection consumer.TxProjection = payoutsprojections.NewPayoutLedger()
	if cfg.Hooks.WrapPayoutsTxProjection != nil {
		ledgerProjection = cfg.Hooks.WrapPayoutsTxProjection(ledgerProjection)
	}

	baseClient := cfg.HTTPClient
	if baseClient == nil {
		baseClient = &http.Client{Timeout: gatewayHTTPTimeout}
	}
	gatewayClient := baseClient
	if cfg.Hooks.WrapHTTPClient != nil {
		gatewayClient = cfg.Hooks.WrapHTTPClient(baseClient)
	}
	gateway := payoutsgateways.NewHTTPBankPayoutGateway(gatewayClient, cfg.BankPayoutBaseURL)

	var bankPolicy consumer.Reactor = payoutsreactors.NewBankPayoutPolicy(gateway, a.commands)
	if cfg.Hooks.WrapPayoutsBankPolicy != nil {
		bankPolicy = cfg.Hooks.WrapPayoutsBankPolicy(bankPolicy)
	}

	return a.startConsumers(ctx, relay, ledgerProjection, bankPolicy)
}

func (a *App) startConsumers(
	ctx context.Context,
	relay consumer.Reactor,
	ledgerProjection consumer.TxProjection,
	bankPolicy consumer.Reactor,
) error {
	expensesPoison := newPoisonHandler(a.pool, insertExpensesDeadLetterSQL)
	payoutsPoison := newPoisonHandler(a.pool, insertPayoutsDeadLetterSQL)

	expensesRegistry := consumer.NewRegistry()
	if err := expensesRegistry.AddReactor(relay,
		consumer.OnStreamTypes(expensespersistence.StreamType),
		consumer.OnEventTypes("ExpenseApproved"),
		consumer.WithMaxRetries(consumerMaxRetries),
		consumer.WithPoisonHandler(expensesPoison),
	); err != nil {
		return err
	}

	payoutsRegistry := consumer.NewRegistry()
	if err := payoutsRegistry.AddTxProjection(ledgerProjection,
		consumer.OnStreamTypes(payoutspersistence.StreamType),
		consumer.OnEventTypes("PayoutQueued", "PayoutExecuted", "PayoutFailed"),
		consumer.WithStartFromBeginning(),
		consumer.WithMaxRetries(consumerMaxRetries),
		consumer.WithPoisonHandler(payoutsPoison),
	); err != nil {
		return err
	}
	if err := payoutsRegistry.AddReactor(bankPolicy,
		consumer.OnStreamTypes(payoutspersistence.StreamType),
		consumer.OnEventTypes("PayoutQueued"),
		consumer.WithMaxRetries(consumerMaxRetries),
		consumer.WithPoisonHandler(payoutsPoison),
	); err != nil {
		return err
	}

	a.daemons = []*consumer.Daemon{
		consumer.New(a.pool, a.rawExpenses, expensesRegistry, daemonOptions("expenses")...),
		consumer.New(a.pool, a.rawPayouts, payoutsRegistry, daemonOptions("payouts")...),
	}
	daemonCtx, daemonCancel := context.WithCancel(context.Background())
	a.daemonCancel = daemonCancel
	for _, daemon := range a.daemons {
		go func(d *consumer.Daemon) {
			_ = d.Start(daemonCtx)
		}(daemon)
	}
	for _, daemon := range a.daemons {
		if err := daemon.WaitReady(ctx); err != nil {
			return fmt.Errorf("bootstrap: consumer wait ready: %w", err)
		}
	}
	return nil
}

func daemonOptions(schema string) []consumer.Option {
	return []consumer.Option{
		consumer.WithInstancesTable(schema + ".consumer_instances"),
		consumer.WithAssignmentsTable(schema + ".consumer_assignments"),
		consumer.WithCheckpointsTable(schema + ".consumer_checkpoints"),
		consumer.WithLeaderLeasesTable(schema + ".consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(50 * time.Millisecond),
		consumer.WithMaxPollInterval(500 * time.Millisecond),
		consumer.WithDispatcherInterval(50 * time.Millisecond),
		consumer.WithHeartbeatInterval(time.Second),
		consumer.WithHeartbeatTimeout(10 * time.Second),
		consumer.WithRebalanceInterval(100 * time.Millisecond),
		consumer.WithBatchPause(25 * time.Millisecond),
	}
}
