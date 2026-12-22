package bootstrap

import (
	"fmt"
	"net/http"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"

	payoutscqrs "treasury-ledger/backend/internal/component/payouts/infra/cqrs"
	"treasury-ledger/backend/internal/component/payouts/infra/gateways"
	payoutspersistence "treasury-ledger/backend/internal/component/payouts/infra/persistence"
	"treasury-ledger/backend/internal/component/payouts/infra/projections"
	"treasury-ledger/backend/internal/component/payouts/infra/reactors"
)

const (
	payoutsConsumerInstancesTable   = "payouts.consumer_instances"
	payoutsConsumerAssignmentsTable = "payouts.consumer_assignments"
	payoutsConsumerCheckpointsTable = "payouts.consumer_checkpoints"
	payoutsConsumerLeaderLeases     = "payouts.consumer_leader_leases"
	payoutReactorMaxRetries         = 3
)

type payoutsModule struct {
	daemon *consumer.Daemon
}

func setupPayoutsModule(
	pool *pgxpool.Pool,
	bankBaseURL string,
	bankHTTPClient *http.Client,
	watermillLogger watermill.LoggerAdapter,
	cmdBus *command.Bus,
	queryBus *query.Bus,
	storeLogger store.Logger,
	observer consumer.Observer,
) (*payoutsModule, error) {
	eventStore := payoutspersistence.NewEventStore()
	snapshotStore := payoutspersistence.NewSnapshotStore()

	payoutAdapter, err := payoutspersistence.NewPayoutAdapter(pool, eventStore, snapshotStore)
	if err != nil {
		return nil, fmt.Errorf("payouts adapter: %w", err)
	}
	auditAdapter, err := payoutspersistence.NewPayoutAuditAdapter(pool, eventStore, snapshotStore)
	if err != nil {
		return nil, fmt.Errorf("payout audit adapter: %w", err)
	}
	if err := payoutscqrs.RegisterCommands(cmdBus, payoutAdapter, auditAdapter); err != nil {
		return nil, fmt.Errorf("payouts commands: %w", err)
	}
	if err := payoutscqrs.RegisterQueries(queryBus, pool); err != nil {
		return nil, fmt.Errorf("payouts queries: %w", err)
	}

	gateway := gateways.NewBankPayoutGateway(bankBaseURL, bankHTTPClient)
	dispatchReactor := reactors.NewPayoutDispatchReactor(watermillLogger)
	bankTransferReactor := reactors.NewBankTransferReactor(cmdBus, gateway)
	payoutRetryReactor := reactors.NewPayoutRetryReactor(cmdBus)
	poisonHandler := newPoisonHandler(storeLogger)

	registry := consumer.NewRegistry()
	if err := registry.AddTxReactor(
		dispatchReactor,
		consumer.OnStreamTypes(payoutspersistence.StreamTypePayout),
		consumer.OnEventTypes("PayoutQueued"),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, fmt.Errorf("register payout dispatch reactor: %w", err)
	}
	if err := registry.AddReactor(
		bankTransferReactor,
		consumer.OnStreamTypes(payoutspersistence.StreamTypePayout),
		consumer.OnEventTypes("PayoutSubmissionPrepared"),
		consumer.WithMaxRetries(payoutReactorMaxRetries),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, fmt.Errorf("register bank transfer reactor: %w", err)
	}
	if err := registry.AddReactor(
		payoutRetryReactor,
		consumer.OnStreamTypes(payoutspersistence.StreamTypePayout),
		consumer.OnEventTypes("PayoutFailed"),
		consumer.WithMaxRetries(payoutReactorMaxRetries),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, fmt.Errorf("register payout retry reactor: %w", err)
	}
	if err := registry.AddTxProjection(
		projections.PayoutLedger{},
		consumer.OnStreamTypes(
			payoutspersistence.StreamTypePayout,
			payoutspersistence.StreamTypePayoutAudit,
		),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, fmt.Errorf("register payout ledger projection: %w", err)
	}

	daemon := consumer.New(
		pool,
		eventStore,
		registry,
		consumer.WithLogger(storeLogger),
		consumer.WithObserver(observer),
		consumer.WithInstancesTable(payoutsConsumerInstancesTable),
		consumer.WithAssignmentsTable(payoutsConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(payoutsConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(payoutsConsumerLeaderLeases),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
	)
	return &payoutsModule{daemon: daemon}, nil
}
