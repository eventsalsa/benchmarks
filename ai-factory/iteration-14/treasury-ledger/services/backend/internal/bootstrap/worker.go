package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"golang.org/x/sync/errgroup"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	ledgerdomain "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgerreactors "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/reactors"
	ledgersubs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transfersgw "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transferspersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersproj "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transfersreactors "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transferssubs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/subscribers"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	"github.com/example/treasury-ledger/services/backend/internal/config"
	"github.com/example/treasury-ledger/services/backend/internal/shared/broker"
)

// WorkerRuntime supervises both per-BC consumer daemons and the Watermill subscriber router.
type WorkerRuntime struct {
	logger          *slog.Logger
	readinessBudget time.Duration
	transfersPool   *pgxpool.Pool
	ledgerPool      *pgxpool.Pool
	transfersDaemon *consumer.Daemon
	ledgerDaemon    *consumer.Daemon
	router          *message.Router
	publisher       message.Publisher
	subscribers     []message.Subscriber
}

// NewWorkerRuntime constructs all dedicated worker pools, daemons, Watermill JetStream publisher/subscribers,
// and command buses for async cross-BC choreography.
func NewWorkerRuntime(ctx context.Context, cfg *config.WorkerConfig, logger *slog.Logger, transport http.RoundTripper) (*WorkerRuntime, error) {
	if err := broker.EnsureStream(cfg.NATSURL, broker.DefaultSubjects()); err != nil {
		return nil, err
	}

	transfersPool, err := NewPool(ctx, cfg.TransfersWorkerDBURL.Expose(), cfg.WorkerPoolMaxConns, cfg.IdleInTxTimeout)
	if err != nil {
		return nil, fmt.Errorf("transfers worker pool: %w", err)
	}
	ledgerPool, err := NewPool(ctx, cfg.LedgerWorkerDBURL.Expose(), cfg.WorkerPoolMaxConns, cfg.IdleInTxTimeout)
	if err != nil {
		transfersPool.Close()
		return nil, fmt.Errorf("ledger worker pool: %w", err)
	}

	cleanupOnErr := func() {
		transfersPool.Close()
		ledgerPool.Close()
	}

	enc, err := transferspersist.NewEncryptionBundle(cfg.EncryptionKEKID, cfg.EncryptionKeys)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	transfersCodec, err := transferspersist.NewTransferEventCodec(enc.Envelope, enc.KeyStore)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	transfersRawStore := transferspersist.NewEventStore()
	transfersSnapStore, err := transferspersist.NewSnapshotStore()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	transfersDLQ, err := transferspersist.NewDLQ()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	summaryProj, err := transfersproj.NewTransferSummariesProjection(transfersCodec)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	tRT, err := transferscqrs.NewTransferRuntime(transferscqrs.Dependencies{
		RWDB:           transfersPool,
		RODB:           transfersPool,
		EventStore:     transfersRawStore,
		SnapshotStore:  transfersSnapStore,
		Codec:          transfersCodec,
		Projections:    []cqrspostgres.Projection{summaryProj},
		KeyStore:       enc.KeyStore,
		Envelope:       enc.Envelope,
		CachingKeyring: enc.CachingKeyring,
		SnapshotEvery:  cfg.TransferSnapshotEvery,
	})
	if err != nil {
		cleanupOnErr()
		return nil, err
	}

	ledgerRawStore := ledgerpersist.NewEventStore()
	ledgerSnapStore, err := ledgerpersist.NewSnapshotStore()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	ledgerCodec, err := ledgerpersist.NewEventCodec()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	ledgerDLQ, err := ledgerpersist.NewDLQ()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	balProj, err := ledgerproj.NewAccountBalancesProjection()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	entryProj, err := ledgerproj.NewLedgerEntriesProjection()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	lRT, err := ledgercqrs.NewLedgerRuntime(ledgercqrs.Dependencies{
		RWDB:                    ledgerPool,
		RODB:                    ledgerPool,
		EventStore:              ledgerRawStore,
		SnapshotStore:           ledgerSnapStore,
		Codec:                   ledgerCodec,
		AccountProjections:      []cqrspostgres.Projection{balProj},
		JournalEntryProjections: []cqrspostgres.Projection{balProj, entryProj},
		AccountSnapshotEvery:    cfg.AccountSnapshotEvery,
		EntrySnapshotEvery:      cfg.EntrySnapshotEvery,
	})
	if err != nil {
		cleanupOnErr()
		return nil, err
	}

	cmdBus, err := NewCommandBus()
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	confirmH, err := transferscqrs.NewConfirmLedgerPostingHandler(tRT)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	if err := command.Register[domain.ConfirmLedgerPosting](cmdBus, confirmH); err != nil {
		cleanupOnErr()
		return nil, err
	}
	confirmRevH, err := transferscqrs.NewConfirmTransferReversalHandler(tRT)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	if err := command.Register[domain.ConfirmTransferReversal](cmdBus, confirmRevH); err != nil {
		cleanupOnErr()
		return nil, err
	}
	postH := ledgercqrs.NewPostJournalEntryHandler(lRT)
	if err := command.Register[*ledgercmdsv1.PostJournalEntry](cmdBus, postH); err != nil {
		cleanupOnErr()
		return nil, err
	}
	postDomainH := ledgercqrs.NewPostDomainJournalEntryHandler(lRT)
	if err := command.Register[ledgerdomain.PostJournalEntry](cmdBus, postDomainH); err != nil {
		cleanupOnErr()
		return nil, err
	}

	wmLogger := broker.NewSlogAdapter(logger)
	marshaler := broker.RawHeaderMarshaler{}
	pub, err := wmnats.NewPublisher(wmnats.PublisherConfig{
		URL:       cfg.NATSURL,
		Marshaler: marshaler,
		JetStream: wmnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
		},
	}, wmLogger)
	if err != nil {
		cleanupOnErr()
		return nil, fmt.Errorf("create nats publisher: %w", err)
	}

	// Outbound payment provider client (transport injectable for tests).
	providerClient, err := transfersgw.NewHTTPPaymentProviderClient(cfg.PaymentProviderURL, cfg.PaymentProviderTimeout, transport)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	// Transfers daemon (dedicated transfers_worker pool, LeaderStrategyLease + DispatcherStrategyPoll).
	paySubReactor, err := transfersreactors.NewPaymentSubmissionReactor(transfersPool, transfersRawStore, transfersCodec, providerClient)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	settledRelay, err := transfersreactors.NewTransferSettledRelay(transfersCodec, pub)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	notifiedRelay, err := transfersreactors.NewCustomerNotifiedRelay(transfersPool, transfersCodec, pub)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	reversedRelay, err := transfersreactors.NewTransferReversedRelay(transfersCodec, pub)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	reversalNotifiedRelay, err := transfersreactors.NewCustomerReversalNotifiedRelay(transfersPool, transfersCodec, pub)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	tPoison := broker.NewConsumerPoisonHandler(transfersPool, transfersDLQ, cfg.ConsumerMaxRetries)
	tReg := consumer.NewRegistry()
	if err := tReg.AddReactor(paySubReactor,
		consumer.OnStreamTypes(transferspersist.StreamTypeTransfer),
		consumer.OnEventTypes("TransferInitiated", "TransferApproved"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(tPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	if err := tReg.AddReactor(settledRelay,
		consumer.OnStreamTypes(transferspersist.StreamTypeTransfer),
		consumer.OnEventTypes("TransferSettled"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(tPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	if err := tReg.AddReactor(notifiedRelay,
		consumer.OnStreamTypes(transferspersist.StreamTypeTransfer),
		consumer.OnEventTypes("TransferPostingConfirmed"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(tPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	if err := tReg.AddReactor(reversedRelay,
		consumer.OnStreamTypes(transferspersist.StreamTypeTransfer),
		consumer.OnEventTypes("TransferReversed"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(tPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	if err := tReg.AddReactor(reversalNotifiedRelay,
		consumer.OnStreamTypes(transferspersist.StreamTypeTransfer),
		consumer.OnEventTypes("TransferReversalConfirmed"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(tPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	transfersDaemon, err := consumer.New(
		transfersPool,
		transfersRawStore,
		tReg,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(transferspersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(transferspersist.ConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(transferspersist.ConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(transferspersist.ConsumerLeaderLeasesTbl),
		consumer.WithPollInterval(250*time.Millisecond),
		consumer.WithMaxPollInterval(2*time.Second),
		consumer.WithHeartbeatInterval(250*time.Millisecond),
		consumer.WithHeartbeatTimeout(5*time.Second),
		consumer.WithRebalanceInterval(100*time.Millisecond),
		consumer.WithShutdownTimeout(5*time.Second),
	)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	// Ledger daemon (dedicated ledger_worker pool).
	entryRelay, err := ledgerreactors.NewJournalEntryPostedRelay(pub)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	entryV2Relay, err := ledgerreactors.NewJournalEntryPostedV2Relay(pub)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	lPoison := broker.NewConsumerPoisonHandler(ledgerPool, ledgerDLQ, cfg.ConsumerMaxRetries)
	lReg := consumer.NewRegistry()
	if err := lReg.AddReactor(entryRelay,
		consumer.OnStreamTypes(ledgerpersist.StreamTypeJournalEntry),
		consumer.OnEventTypes("JournalEntryPosted"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(lPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	if err := lReg.AddReactor(entryV2Relay,
		consumer.OnStreamTypes(ledgerpersist.StreamTypeJournalEntry),
		consumer.OnEventTypes("JournalEntryPosted"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(cfg.ConsumerMaxRetries),
		consumer.WithPoisonHandler(lPoison),
	); err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}
	ledgerDaemon, err := consumer.New(
		ledgerPool,
		ledgerRawStore,
		lReg,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(ledgerpersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(ledgerpersist.ConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(ledgerpersist.ConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(ledgerpersist.ConsumerLeaderLeasesTbl),
		consumer.WithPollInterval(250*time.Millisecond),
		consumer.WithMaxPollInterval(2*time.Second),
		consumer.WithHeartbeatInterval(250*time.Millisecond),
		consumer.WithHeartbeatTimeout(5*time.Second),
		consumer.WithRebalanceInterval(100*time.Millisecond),
		consumer.WithShutdownTimeout(5*time.Second),
	)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	// Watermill consumer router with per-handler outermost middleware:
	// Durable DLQ -> Bounded Retry (3x exp backoff) -> Panic Recoverer -> Inbound ACL Handler.
	router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	ledgerSub, err := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              cfg.NATSURL,
		QueueGroupPrefix: "ledger_journal_posting_policy",
		SubscribersCount: 1,
		CloseTimeout:     5 * time.Second,
		AckWaitTimeout:   15 * time.Second,
		SubscribeTimeout: 5 * time.Second,
		Unmarshaler:      marshaler,
		JetStream: wmnats.JetStreamConfig{
			Disabled:         false,
			AutoProvision:    false,
			DurablePrefix:    "ledger_journal_posting_policy",
			SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)},
		},
	}, wmLogger)
	if err != nil {
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	transfersSub, err := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              cfg.NATSURL,
		QueueGroupPrefix: "transfers_ledger_confirmation_policy",
		SubscribersCount: 1,
		CloseTimeout:     5 * time.Second,
		AckWaitTimeout:   15 * time.Second,
		SubscribeTimeout: 5 * time.Second,
		Unmarshaler:      marshaler,
		JetStream: wmnats.JetStreamConfig{
			Disabled:         false,
			AutoProvision:    false,
			DurablePrefix:    "transfers_ledger_confirmation_policy",
			SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)},
		},
	}, wmLogger)
	if err != nil {
		_ = ledgerSub.Close()
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	ledgerRevSub, err := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              cfg.NATSURL,
		QueueGroupPrefix: "ledger_reversal_posting_policy",
		SubscribersCount: 1,
		CloseTimeout:     5 * time.Second,
		AckWaitTimeout:   15 * time.Second,
		SubscribeTimeout: 5 * time.Second,
		Unmarshaler:      marshaler,
		JetStream: wmnats.JetStreamConfig{
			Disabled:         false,
			AutoProvision:    false,
			DurablePrefix:    "ledger_reversal_posting_policy",
			SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)},
		},
	}, wmLogger)
	if err != nil {
		_ = transfersSub.Close()
		_ = ledgerSub.Close()
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	transfersRevSub, err := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              cfg.NATSURL,
		QueueGroupPrefix: "transfers_reversal_confirmation_policy",
		SubscribersCount: 1,
		CloseTimeout:     5 * time.Second,
		AckWaitTimeout:   15 * time.Second,
		SubscribeTimeout: 5 * time.Second,
		Unmarshaler:      marshaler,
		JetStream: wmnats.JetStreamConfig{
			Disabled:         false,
			AutoProvision:    false,
			DurablePrefix:    "transfers_reversal_confirmation_policy",
			SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)},
		},
	}, wmLogger)
	if err != nil {
		_ = ledgerRevSub.Close()
		_ = transfersSub.Close()
		_ = ledgerSub.Close()
		_ = pub.Close()
		cleanupOnErr()
		return nil, err
	}

	closeSubs := func() {
		_ = transfersRevSub.Close()
		_ = ledgerRevSub.Close()
		_ = transfersSub.Close()
		_ = ledgerSub.Close()
		_ = pub.Close()
		cleanupOnErr()
	}

	transferSettledACL, err := ledgersubs.NewTransferSettledSubscriber(cmdBus)
	if err != nil {
		closeSubs()
		return nil, err
	}
	entryPostedACL, err := transferssubs.NewJournalEntryPostedSubscriber(cmdBus)
	if err != nil {
		closeSubs()
		return nil, err
	}
	transferReversedACL, err := ledgersubs.NewTransferReversedSubscriber(cmdBus)
	if err != nil {
		closeSubs()
		return nil, err
	}
	entryPostedV2ACL, err := transferssubs.NewJournalEntryPostedV2Subscriber(cmdBus)
	if err != nil {
		closeSubs()
		return nil, err
	}

	retryMW := broker.NewRetryMiddleware(cfg.WatermillMaxRetries)
	lHandler := router.AddConsumerHandler(
		"ledger_journal_posting_policy",
		transferspublic.TopicTransferSettled,
		ledgerSub,
		transferSettledACL.Handle,
	)
	lHandler.AddMiddleware(
		broker.NewWatermillDLQMiddleware(ledgerPool, ledgerDLQ, "ledger_journal_posting_policy", transferspublic.TopicTransferSettled, cfg.WatermillMaxRetries), //nolint:contextcheck // Watermill middleware extracts context from msg.Context().
		retryMW.Middleware,
		middleware.Recoverer,
	)

	tHandler := router.AddConsumerHandler(
		"transfers_ledger_confirmation_policy",
		ledgerpublic.TopicJournalEntryPosted,
		transfersSub,
		entryPostedACL.Handle,
	)
	tHandler.AddMiddleware(
		broker.NewWatermillDLQMiddleware(transfersPool, transfersDLQ, "transfers_ledger_confirmation_policy", ledgerpublic.TopicJournalEntryPosted, cfg.WatermillMaxRetries), //nolint:contextcheck // Watermill middleware extracts context from msg.Context().
		retryMW.Middleware,
		middleware.Recoverer,
	)

	lRevHandler := router.AddConsumerHandler(
		"ledger_reversal_posting_policy",
		transferspublic.TopicTransferReversed,
		ledgerRevSub,
		transferReversedACL.Handle,
	)
	lRevHandler.AddMiddleware(
		broker.NewWatermillDLQMiddleware(ledgerPool, ledgerDLQ, "ledger_reversal_posting_policy", transferspublic.TopicTransferReversed, cfg.WatermillMaxRetries), //nolint:contextcheck // Watermill middleware extracts context from msg.Context().
		retryMW.Middleware,
		middleware.Recoverer,
	)

	tRevHandler := router.AddConsumerHandler(
		"transfers_reversal_confirmation_policy",
		ledgerpublic.TopicJournalEntryPostedV2,
		transfersRevSub,
		entryPostedV2ACL.Handle,
	)
	tRevHandler.AddMiddleware(
		broker.NewWatermillDLQMiddleware(transfersPool, transfersDLQ, "transfers_reversal_confirmation_policy", ledgerpublic.TopicJournalEntryPostedV2, cfg.WatermillMaxRetries), //nolint:contextcheck // Watermill middleware extracts context from msg.Context().
		retryMW.Middleware,
		middleware.Recoverer,
	)

	return &WorkerRuntime{
		logger:          logger,
		readinessBudget: cfg.ConsumerReadinessTimeout,
		transfersPool:   transfersPool,
		ledgerPool:      ledgerPool,
		transfersDaemon: transfersDaemon,
		ledgerDaemon:    ledgerDaemon,
		router:          router,
		publisher:       pub,
		subscribers:     []message.Subscriber{ledgerSub, transfersSub, ledgerRevSub, transfersRevSub},
	}, nil
}

// Run supervises both consumer daemons and the Watermill router together until ctx cancels or one fails.
func (w *WorkerRuntime) Run(ctx context.Context) error {
	defer w.Close()

	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := w.transfersDaemon.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("transfers daemon: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		if err := w.ledgerDaemon.Start(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("ledger daemon: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		if err := w.router.Run(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			return fmt.Errorf("watermill router: %w", err)
		}
		return nil
	})

	readyCtx, cancelReady := context.WithTimeout(gCtx, w.readinessBudget)
	defer cancelReady()
	if err := w.transfersDaemon.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("transfers daemon readiness: %w", err)
	}
	if err := w.ledgerDaemon.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("ledger daemon readiness: %w", err)
	}
	select {
	case <-w.router.Running():
	case <-readyCtx.Done():
		return fmt.Errorf("watermill router readiness: %w", readyCtx.Err())
	}

	w.logger.Info("worker started")
	return g.Wait()
}

// Close releases broker and database pool resources cleanly.
func (w *WorkerRuntime) Close() {
	_ = w.router.Close()
	for _, s := range w.subscribers {
		_ = s.Close()
	}
	_ = w.publisher.Close()
	w.transfersPool.Close()
	w.ledgerPool.Close()
}
