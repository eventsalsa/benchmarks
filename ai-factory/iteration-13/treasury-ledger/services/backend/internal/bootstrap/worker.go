package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	storepostgres "eventsalsa.dev/store/postgres"

	ledgergateways "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/gateways"
	ledgermessaging "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/messaging"
	ledgerreactors "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/reactors"
	ledgersubscribers "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	transfersgateways "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transfersmessaging "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	transfersreactors "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

const (
	defaultMaxRetries = 3
)

// WorkerRuntime bundles the daemons and Watermill router supervised by cmd/worker.
type WorkerRuntime struct {
	TransfersDaemon *consumer.Daemon
	LedgerDaemon    *consumer.Daemon
	Router          *message.Router
	Logger          *slog.Logger
}

// BuildTransfersDaemon creates the transfers consumer.Daemon (PgBouncer-safe lease + poll)
// running ProviderDispatchPolicy, TransferSettledRelay, and TransferReversedRelay independently.
func BuildTransfersDaemon(
	pool *pgxpool.Pool,
	rawStore *storepostgres.Store,
	providerPolicy consumer.Reactor,
	settledRelay consumer.Reactor,
	reversedRelay consumer.Reactor,
	startFromBeginning bool,
) (*consumer.Daemon, error) {
	q, err := transfersmessaging.NewDLQ()
	if err != nil {
		return nil, err
	}
	poison := transfersreactors.NewConsumerPoisonHandler(pool, q, defaultMaxRetries)

	startOpt := consumer.WithStartFromHead()
	if startFromBeginning {
		startOpt = consumer.WithStartFromBeginning()
	}

	registry := consumer.NewRegistry()
	if err := registry.Add(
		providerPolicy,
		consumer.OnStreamTypes("Transfer"),
		consumer.OnEventTypes("TransferCreated", "TransferApproved"),
		startOpt,
		consumer.WithMaxRetries(defaultMaxRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("register ProviderDispatchPolicy: %w", err)
	}
	if err := registry.Add(
		settledRelay,
		consumer.OnStreamTypes("Transfer"),
		consumer.OnEventTypes("TransferSettled"),
		startOpt,
		consumer.WithMaxRetries(defaultMaxRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("register TransferSettledRelay: %w", err)
	}
	if err := registry.Add(
		reversedRelay,
		consumer.OnStreamTypes("Transfer"),
		consumer.OnEventTypes("TransferReversed"),
		startOpt,
		consumer.WithMaxRetries(defaultMaxRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("register TransferReversedRelay: %w", err)
	}

	return consumer.New(
		pool,
		rawStore,
		registry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable("transfers.consumer_instances"),
		consumer.WithAssignmentsTable("transfers.consumer_assignments"),
		consumer.WithCheckpointsTable("transfers.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("transfers.consumer_leader_leases"),
		consumer.WithBatchSize(50),
		consumer.WithPollInterval(100*time.Millisecond),
		consumer.WithMaxPollInterval(500*time.Millisecond),
		consumer.WithHeartbeatInterval(250*time.Millisecond),
		consumer.WithHeartbeatTimeout(5*time.Second),
		consumer.WithRebalanceInterval(100*time.Millisecond),
		consumer.WithShutdownTimeout(5*time.Second),
	)
}

// BuildLedgerDaemon creates the ledger consumer.Daemon (PgBouncer-safe lease + poll)
// running CustomerNotificationPolicy, JournalEntryPostedRelay, and JournalEntryReversedRelay independently.
func BuildLedgerDaemon(
	pool *pgxpool.Pool,
	rawStore *storepostgres.Store,
	notifPolicy consumer.Reactor,
	journalRelay consumer.Reactor,
	journalReversedRelay consumer.Reactor,
	startFromBeginning bool,
) (*consumer.Daemon, error) {
	q, err := ledgermessaging.NewDLQ()
	if err != nil {
		return nil, err
	}
	poison := ledgerreactors.NewConsumerPoisonHandler(pool, q, defaultMaxRetries)

	startOpt := consumer.WithStartFromHead()
	if startFromBeginning {
		startOpt = consumer.WithStartFromBeginning()
	}

	registry := consumer.NewRegistry()
	if err := registry.Add(
		notifPolicy,
		consumer.OnStreamTypes("JournalEntry"),
		consumer.OnEventTypes("JournalEntryPosted", "ReversalJournalEntryPosted"),
		startOpt,
		consumer.WithMaxRetries(defaultMaxRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("register CustomerNotificationPolicy: %w", err)
	}
	if err := registry.Add(
		journalRelay,
		consumer.OnStreamTypes("JournalEntry"),
		consumer.OnEventTypes("JournalEntryPosted"),
		startOpt,
		consumer.WithMaxRetries(defaultMaxRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("register JournalEntryPostedRelay: %w", err)
	}
	if err := registry.Add(
		journalReversedRelay,
		consumer.OnStreamTypes("JournalEntry"),
		consumer.OnEventTypes("ReversalJournalEntryPosted"),
		startOpt,
		consumer.WithMaxRetries(defaultMaxRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("register JournalEntryReversedRelay: %w", err)
	}

	return consumer.New(
		pool,
		rawStore,
		registry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable("ledger.consumer_instances"),
		consumer.WithAssignmentsTable("ledger.consumer_assignments"),
		consumer.WithCheckpointsTable("ledger.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("ledger.consumer_leader_leases"),
		consumer.WithBatchSize(50),
		consumer.WithPollInterval(100*time.Millisecond),
		consumer.WithMaxPollInterval(500*time.Millisecond),
		consumer.WithHeartbeatInterval(250*time.Millisecond),
		consumer.WithHeartbeatTimeout(5*time.Second),
		consumer.WithRebalanceInterval(100*time.Millisecond),
		consumer.WithShutdownTimeout(5*time.Second),
	)
}

// BuildSubscriberRouter constructs the Watermill router hosting the durable
// SettlementLedgerPolicy and ReversalLedgerPolicy subscriptions with outermost-first
// middleware: Durable DLQ -> Bounded Retry -> Panic Recovery -> Handler.
func BuildSubscriberRouter(
	pool *pgxpool.Pool,
	settlementSub message.Subscriber,
	settlementHandler func(*message.Message) error,
	reversalSub message.Subscriber,
	reversalHandler func(*message.Message) error,
	logger *slog.Logger,
) (*message.Router, error) {
	wmLogger := watermill.NewSlogLogger(logger)
	router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return nil, err
	}
	q, err := ledgermessaging.NewDLQ()
	if err != nil {
		return nil, err
	}

	sH := router.AddConsumerHandler(
		"SettlementLedgerPolicy",
		transferseventsv1.TopicTransferSettled,
		settlementSub,
		settlementHandler,
	)
	sH.AddMiddleware(ledgermessaging.ConsumerMiddlewares(pool, q, "SettlementLedgerPolicy", transferseventsv1.TopicTransferSettled, defaultMaxRetries)...)

	rH := router.AddConsumerHandler(
		"ReversalLedgerPolicy",
		transferseventsv1.TopicTransferReversed,
		reversalSub,
		reversalHandler,
	)
	rH.AddMiddleware(ledgermessaging.ConsumerMiddlewares(pool, q, "ReversalLedgerPolicy", transferseventsv1.TopicTransferReversed, defaultMaxRetries)...)

	return router, nil
}

// WorkerRuntimeParams configures BuildWorkerRuntime.
type WorkerRuntimeParams struct {
	TransfersPool          *pgxpool.Pool
	LedgerPool             *pgxpool.Pool
	TransfersWiring        *TransfersWiring
	LedgerWiring           *LedgerWiring
	CmdBus                 *command.Bus
	Publisher              message.Publisher
	SettlementSubscriber   message.Subscriber
	ReversalSubscriber     message.Subscriber
	PaymentProviderURL     string
	NotificationServiceURL string
	HTTPTransport          http.RoundTripper
	HTTPClientTimeout      time.Duration
	StartFromBeginning     bool
	Logger                 *slog.Logger
}

// BuildWorkerRuntime constructs the full production WorkerRuntime from wired seams.
func BuildWorkerRuntime(p WorkerRuntimeParams) (*WorkerRuntime, error) {
	providerGW, err := transfersgateways.NewHTTPPaymentProviderGateway(p.PaymentProviderURL, p.HTTPTransport, p.HTTPClientTimeout)
	if err != nil {
		return nil, err
	}
	notifierGW, err := ledgergateways.NewHTTPNotificationService(p.NotificationServiceURL, p.HTTPTransport, p.HTTPClientTimeout)
	if err != nil {
		return nil, err
	}
	settledPub, err := transfersmessaging.NewNATSTransferSettledPublisher(p.Publisher)
	if err != nil {
		return nil, err
	}
	reversedPub, err := transfersmessaging.NewNATSTransferReversedPublisher(p.Publisher)
	if err != nil {
		return nil, err
	}
	journalPub, err := ledgermessaging.NewNATSJournalEntryPostedPublisher(p.Publisher)
	if err != nil {
		return nil, err
	}
	journalReversedPub, err := ledgermessaging.NewNATSJournalEntryReversedPublisher(p.Publisher)
	if err != nil {
		return nil, err
	}
	providerPolicy, err := transfersreactors.NewProviderDispatchPolicy(p.TransfersPool, p.TransfersWiring.RawStore, p.TransfersWiring.EventCodec, providerGW, p.CmdBus)
	if err != nil {
		return nil, err
	}
	settledRelay, err := transfersreactors.NewTransferSettledRelay(p.TransfersPool, p.TransfersWiring.EventCodec, settledPub)
	if err != nil {
		return nil, err
	}
	reversedRelay, err := transfersreactors.NewTransferReversedRelay(p.TransfersPool, p.TransfersWiring.EventCodec, reversedPub)
	if err != nil {
		return nil, err
	}
	transfersDaemon, err := BuildTransfersDaemon(p.TransfersPool, p.TransfersWiring.RawStore, providerPolicy, settledRelay, reversedRelay, p.StartFromBeginning)
	if err != nil {
		return nil, err
	}
	notifPolicy, err := ledgerreactors.NewCustomerNotificationPolicy(p.LedgerPool, p.LedgerWiring.EventCodec, notifierGW)
	if err != nil {
		return nil, err
	}
	journalRelay, err := ledgerreactors.NewJournalEntryPostedRelay(p.LedgerPool, p.LedgerWiring.EventCodec, journalPub)
	if err != nil {
		return nil, err
	}
	journalReversedRelay, err := ledgerreactors.NewJournalEntryReversedRelay(p.LedgerPool, p.LedgerWiring.EventCodec, journalReversedPub)
	if err != nil {
		return nil, err
	}
	ledgerDaemon, err := BuildLedgerDaemon(p.LedgerPool, p.LedgerWiring.RawStore, notifPolicy, journalRelay, journalReversedRelay, p.StartFromBeginning)
	if err != nil {
		return nil, err
	}
	settlementHandler, err := ledgersubscribers.NewSettlementLedgerHandler(p.CmdBus)
	if err != nil {
		return nil, err
	}
	reversalHandler, err := ledgersubscribers.NewReversalLedgerHandler(p.CmdBus)
	if err != nil {
		return nil, err
	}
	router, err := BuildSubscriberRouter(
		p.LedgerPool,
		p.SettlementSubscriber, settlementHandler.HandleMessage,
		p.ReversalSubscriber, reversalHandler.HandleMessage,
		p.Logger,
	)
	if err != nil {
		return nil, err
	}
	return &WorkerRuntime{
		TransfersDaemon: transfersDaemon,
		LedgerDaemon:    ledgerDaemon,
		Router:          router,
		Logger:          p.Logger,
	}, nil
}

// Run supervises both consumer.Daemons and the Watermill subscriber router together
// using errgroup.WithContext and WaitReady.
func (w *WorkerRuntime) Run(ctx context.Context) error {
	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return w.TransfersDaemon.Start(gCtx)
	})
	g.Go(func() error {
		return w.LedgerDaemon.Start(gCtx)
	})
	g.Go(func() error {
		return w.Router.Run(gCtx)
	})

	readyCtx, cancel := context.WithTimeout(gCtx, 15*time.Second)
	defer cancel()
	if err := w.TransfersDaemon.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("transfers daemon failed readiness: %w", err)
	}
	if err := w.LedgerDaemon.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("ledger daemon failed readiness: %w", err)
	}
	<-w.Router.Running()
	w.Logger.Info("worker runtime ready",
		"daemons", []string{"transfers", "ledger"},
		"subscribers", []string{"SettlementLedgerPolicy", "ReversalLedgerPolicy"},
	)

	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
