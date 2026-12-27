package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"golang.org/x/sync/errgroup"

	dlqpostgres "eventsalsa.dev/dlq/postgres"

	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditpersist "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	auditproj "github.com/example/library-loans/services/backend/internal/component/audit/infra/projections"
	auditsub "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"

	billingcqrs "github.com/example/library-loans/services/backend/internal/component/billing/infra/cqrs"
	billingpersist "github.com/example/library-loans/services/backend/internal/component/billing/infra/persistence"
	billingproj "github.com/example/library-loans/services/backend/internal/component/billing/infra/projections"
	billingsub "github.com/example/library-loans/services/backend/internal/component/billing/infra/subscribers"

	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogmsg "github.com/example/library-loans/services/backend/internal/component/catalog/infra/messaging"
	catalogpersist "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	catalogproj "github.com/example/library-loans/services/backend/internal/component/catalog/infra/projections"
	catalogsub "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"

	lendingcqrs "github.com/example/library-loans/services/backend/internal/component/lending/infra/cqrs"
	lendingmsg "github.com/example/library-loans/services/backend/internal/component/lending/infra/messaging"
	lendingpersist "github.com/example/library-loans/services/backend/internal/component/lending/infra/persistence"
	lendingproj "github.com/example/library-loans/services/backend/internal/component/lending/infra/projections"
	lendingsub "github.com/example/library-loans/services/backend/internal/component/lending/infra/subscribers"
	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"

	patronsmsg "github.com/example/library-loans/services/backend/internal/component/patrons/infra/messaging"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"

	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

// RunWorkers runs isolated outbox forwarders and independent JetStream consumer groups
// using dedicated <bc>_worker database pools supervised with errgroup.WithContext.
func RunWorkers(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	wmLogger := msgkit.NewWatermillSlogLogger(logger)

	nc, err := msgkit.ConnectNATS(cfg.NATSURL)
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()

	if _, err := msgkit.EnsureJetStreamStream(nc, cfg.NATSStreamName); err != nil {
		return err
	}

	jsPub, err := msgkit.NewJetStreamPublisher(nc, wmLogger)
	if err != nil {
		return fmt.Errorf("init jetstream publisher: %w", err)
	}
	defer func() { _ = jsPub.Close() }()

	poolOpts := PoolOptions{MaxConns: 8, MinConns: 1, IdleTxTimeout: cfg.IdleTxTimeout}
	openPool := func(name string, dsn config.Secret) (*pgxpool.Pool, error) {
		p, pErr := NewPool(ctx, dsn.Expose(), poolOpts)
		if pErr != nil {
			return nil, fmt.Errorf("open %s worker pool: %w", name, pErr)
		}
		return p, nil
	}

	patronsPool, err := openPool("patrons", cfg.PatronsWorkerURL)
	if err != nil {
		return err
	}
	defer patronsPool.Close()

	catalogPool, err := openPool("catalog", cfg.CatalogWorkerURL)
	if err != nil {
		return err
	}
	defer catalogPool.Close()

	lendingPool, err := openPool("lending", cfg.LendingWorkerURL)
	if err != nil {
		return err
	}
	defer lendingPool.Close()

	billingPool, err := openPool("billing", cfg.BillingWorkerURL)
	if err != nil {
		return err
	}
	defer billingPool.Close()

	auditPool, err := openPool("audit", cfg.AuditWorkerURL)
	if err != nil {
		return err
	}
	defer auditPool.Close()

	// Dedicated forwarder routers (zero consumer retry/DLQ middleware).
	fwdPatrons, err := newOutboxForwarder("patrons", patronsPool, patronsmsg.OutboxMessagesTable, patronsmsg.OutboxOffsetsTable, patronsmsg.ForwarderTopic, jsPub, wmLogger)
	if err != nil {
		return err
	}
	fwdCatalog, err := newOutboxForwarder("catalog", catalogPool, catalogmsg.OutboxMessagesTable, catalogmsg.OutboxOffsetsTable, catalogmsg.ForwarderTopic, jsPub, wmLogger)
	if err != nil {
		return err
	}
	fwdLending, err := newOutboxForwarder("lending", lendingPool, lendingmsg.OutboxMessagesTable, lendingmsg.OutboxOffsetsTable, lendingmsg.ForwarderTopic, jsPub, wmLogger)
	if err != nil {
		return err
	}

	// Independent consumer routers per bounded context.
	consCatalog, err := buildCatalogConsumer(catalogPool, nc, cfg.DLQMaxRetries, wmLogger)
	if err != nil {
		return err
	}
	consLending, err := buildLendingConsumer(lendingPool, nc, cfg.DLQMaxRetries, wmLogger)
	if err != nil {
		return err
	}
	consBilling, err := buildBillingConsumer(billingPool, nc, cfg.DLQMaxRetries, wmLogger)
	if err != nil {
		return err
	}
	consAudit, err := buildAuditConsumer(auditPool, nc, cfg.DLQMaxRetries, wmLogger)
	if err != nil {
		return err
	}

	g, gCtx := errgroup.WithContext(ctx)
	runLoop := func(name string, run func(context.Context) error) {
		g.Go(func() error {
			logger.Info("starting worker loop", "loop", name)
			if err := run(gCtx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		})
	}

	runLoop("forwarder-patrons", fwdPatrons.Run)
	runLoop("forwarder-catalog", fwdCatalog.Run)
	runLoop("forwarder-lending", fwdLending.Run)
	runLoop("consumer-catalog", consCatalog.Run)
	runLoop("consumer-lending", consLending.Run)
	runLoop("consumer-billing", consBilling.Run)
	runLoop("consumer-audit", consAudit.Run)

	return g.Wait()
}

func newOutboxForwarder(
	bc string,
	pool *pgxpool.Pool,
	messagesTable, offsetsTable, forwarderTopic string,
	outPub message.Publisher,
	logger watermill.LoggerAdapter,
) (*forwarder.Forwarder, error) {
	sqlSub, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			SchemaAdapter:    msgkit.NewOutboxSchema(messagesTable),
			OffsetsAdapter:   msgkit.NewOffsetsAdapter(offsetsTable),
			InitializeSchema: false,
			ConsumerGroup:    bc + "_outbox_forwarder",
			BackoffManager:   watermillsql.NewDefaultBackoffManager(50*time.Millisecond, 500*time.Millisecond),
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox subscriber (%s): %w", bc, err)
	}
	return forwarder.NewForwarder(sqlSub, outPub, logger, forwarder.Config{
		ForwarderTopic: forwarderTopic,
		CloseTimeout:   5 * time.Second,
	})
}

func addConsumerHandler(
	router *message.Router,
	pool *pgxpool.Pool,
	q *dlqpostgres.DLQ,
	sub message.Subscriber,
	name, topic string,
	maxRetries int,
	fn func(*message.Message) error,
) {
	h := router.AddConsumerHandler(name, topic, sub, fn)
	retryMW := msgkit.NewRetryMiddleware(maxRetries)
	// Outermost-first: Durable DLQ -> Bounded Retry -> Panic Recovery -> Handler.
	h.AddMiddleware(
		msgkit.NewWatermillDLQMiddleware(pool, q, name, topic, maxRetries),
		retryMW.Middleware,
		middleware.Recoverer,
	)
}

func buildCatalogConsumer(pool *pgxpool.Pool, nc *nats.Conn, maxRetries int, logger watermill.LoggerAdapter) (*message.Router, error) {
	q, err := NewDLQStore("catalog")
	if err != nil {
		return nil, err
	}
	proj := catalogproj.CatalogProjector{}
	booksAdapter := catalogpersist.NewBookAdapter(pool, proj)
	copyStore := catalogpersist.NewCopyStore(pool, proj, catalogmsg.OutboxWriter{Logger: logger})
	bus, err := NewCommandBus(catalogcqrs.ClassifyError, catalogcqrs.IsRetryable)
	if err != nil {
		return nil, err
	}
	if err := catalogcqrs.RegisterCommands(bus, booksAdapter, copyStore.Adapter(), copyStore); err != nil {
		return nil, err
	}
	h := catalogsub.LendingEventsHandler{Bus: bus}

	sub, err := msgkit.NewJetStreamSubscriber(nc, "catalog_worker", logger)
	if err != nil {
		return nil, err
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	addConsumerHandler(router, pool, q, sub, "catalog.loan_checked_out", lendingpub.TopicLoanCheckedOutV1, maxRetries, h.HandleLoanCheckedOut)
	addConsumerHandler(router, pool, q, sub, "catalog.loan_returned", lendingpub.TopicLoanReturnedV1, maxRetries, h.HandleLoanReturned)
	return router, nil
}

func buildLendingConsumer(pool *pgxpool.Pool, nc *nats.Conn, maxRetries int, logger watermill.LoggerAdapter) (*message.Router, error) {
	q, err := NewDLQStore("lending")
	if err != nil {
		return nil, err
	}
	loanAdapter := lendingpersist.NewLoanAdapter(pool, lendingproj.PatronLoansProjector{}, lendingmsg.OutboxWriter{Logger: logger})
	standingStore := lendingpersist.NewStandingStore(pool)
	availStore := lendingpersist.NewAvailabilityStore(pool)
	bus, err := NewCommandBus(lendingcqrs.ClassifyError, lendingcqrs.IsRetryable)
	if err != nil {
		return nil, err
	}
	if err := lendingcqrs.RegisterCommands(bus, loanAdapter, standingStore.Adapter(), availStore.Adapter(), lendingcqrs.SyncAppliers{
		Standings:    standingStore,
		Availability: availStore,
	}); err != nil {
		return nil, err
	}
	ph := lendingsub.PatronsEventsHandler{Bus: bus}
	ch := lendingsub.CatalogEventsHandler{Bus: bus}

	sub, err := msgkit.NewJetStreamSubscriber(nc, "lending_worker", logger)
	if err != nil {
		return nil, err
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	addConsumerHandler(router, pool, q, sub, "lending.patron_registered", patronspub.TopicPatronRegisteredV1, maxRetries, ph.HandlePatronRegistered)
	addConsumerHandler(router, pool, q, sub, "lending.patron_suspended", patronspub.TopicPatronSuspendedV1, maxRetries, ph.HandlePatronSuspended)
	addConsumerHandler(router, pool, q, sub, "lending.patron_reinstated", patronspub.TopicPatronReinstatedV1, maxRetries, ph.HandlePatronReinstated)
	addConsumerHandler(router, pool, q, sub, "lending.patron_erased", patronspub.TopicPatronErasedV1, maxRetries, ph.HandlePatronErased)
	addConsumerHandler(router, pool, q, sub, "lending.copy_added", catalogpub.TopicCopyAddedV1, maxRetries, ch.HandleCopyAdded)
	addConsumerHandler(router, pool, q, sub, "lending.copy_restocked", catalogpub.TopicCopyRestockedV1, maxRetries, ch.HandleCopyRestocked)
	addConsumerHandler(router, pool, q, sub, "lending.copy_quarantined", catalogpub.TopicCopyQuarantinedV1, maxRetries, ch.HandleCopyQuarantined)
	addConsumerHandler(router, pool, q, sub, "lending.copy_retired", catalogpub.TopicCopyRetiredV1, maxRetries, ch.HandleCopyRetired)
	return router, nil
}

func buildBillingConsumer(pool *pgxpool.Pool, nc *nats.Conn, maxRetries int, logger watermill.LoggerAdapter) (*message.Router, error) {
	q, err := NewDLQStore("billing")
	if err != nil {
		return nil, err
	}
	fineAdapter := billingpersist.NewFineAdapter(pool, billingproj.PatronFinesProjector{})
	bus, err := NewCommandBus(billingcqrs.ClassifyError, billingcqrs.IsRetryable)
	if err != nil {
		return nil, err
	}
	if err := billingcqrs.RegisterCommands(bus, fineAdapter); err != nil {
		return nil, err
	}
	h := billingsub.LendingEventsHandler{Bus: bus}

	sub, err := msgkit.NewJetStreamSubscriber(nc, "billing_worker", logger)
	if err != nil {
		return nil, err
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	addConsumerHandler(router, pool, q, sub, "billing.loan_returned", lendingpub.TopicLoanReturnedV1, maxRetries, h.HandleLoanReturned)
	return router, nil
}

func buildAuditConsumer(pool *pgxpool.Pool, nc *nats.Conn, maxRetries int, logger watermill.LoggerAdapter) (*message.Router, error) {
	q, err := NewDLQStore("audit")
	if err != nil {
		return nil, err
	}
	auditAdapter := auditpersist.NewAuditEntryAdapter(pool, auditproj.ReturnAuditLogProjector{})
	bus, err := NewCommandBus(auditcqrs.ClassifyError, auditcqrs.IsRetryable)
	if err != nil {
		return nil, err
	}
	if err := auditcqrs.RegisterCommands(bus, auditAdapter); err != nil {
		return nil, err
	}
	h := auditsub.LendingEventsHandler{Bus: bus}

	sub, err := msgkit.NewJetStreamSubscriber(nc, "audit_worker", logger)
	if err != nil {
		return nil, err
	}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	addConsumerHandler(router, pool, q, sub, "audit.loan_returned", lendingpub.TopicLoanReturnedV1, maxRetries, h.HandleLoanReturned)
	return router, nil
}
