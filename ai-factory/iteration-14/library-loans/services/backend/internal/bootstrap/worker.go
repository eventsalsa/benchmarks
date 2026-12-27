package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"golang.org/x/sync/errgroup"

	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditdb "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	auditsubs "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogdb "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	catalogsubs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	finescqrs "github.com/example/library-loans/services/backend/internal/component/fines/infra/cqrs"
	finesdb "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	finessubs "github.com/example/library-loans/services/backend/internal/component/fines/infra/subscribers"
	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	loanscqrs "github.com/example/library-loans/services/backend/internal/component/loans/infra/cqrs"
	loansdb "github.com/example/library-loans/services/backend/internal/component/loans/infra/persistence"
	loanssubs "github.com/example/library-loans/services/backend/internal/component/loans/infra/subscribers"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patronsdb "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	patronssubs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/subscribers"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"

	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

const defaultConsumerMaxRetries = 3

// RunWorkers connects per-BC worker pools, provisions the JetStream stream, and supervises
// all outbox forwarders (isolated routers) and durable broker consumers until ctx is canceled.
func RunWorkers(ctx context.Context, cfg config.WorkerConfig, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	wmLogger := watermill.NewSlogLogger(logger)
	natsURL := cfg.NATSURL.Expose()

	if err := EnsureJetStreamStream(ctx, natsURL); err != nil {
		return err
	}

	patronsPool, err := NewPGXPool(ctx, cfg.PatronsWorkerDatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("connect patrons worker pool: %w", err)
	}
	defer patronsPool.Close()

	catalogPool, err := NewPGXPool(ctx, cfg.CatalogWorkerDatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("connect catalog worker pool: %w", err)
	}
	defer catalogPool.Close()

	loansPool, err := NewPGXPool(ctx, cfg.LoansWorkerDatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("connect loans worker pool: %w", err)
	}
	defer loansPool.Close()

	finesPool, err := NewPGXPool(ctx, cfg.FinesWorkerDatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("connect fines worker pool: %w", err)
	}
	defer finesPool.Close()

	auditPool, err := NewPGXPool(ctx, cfg.AuditWorkerDatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("connect audit worker pool: %w", err)
	}
	defer auditPool.Close()

	// Dedicated JetStream publisher for outbox forwarders (no consumer middleware).
	jetPub, err := NewNATSPublisher(natsURL, wmLogger)
	if err != nil {
		return fmt.Errorf("create nats publisher: %w", err)
	}
	defer func() { _ = jetPub.Close() }()

	// Build isolated forwarder instances (each relays opaque envelopes only).
	type fwdSpec struct {
		name  string
		pool  *pgxpool.Pool
		table string
		off   string
		topic string
	}
	fwds := []*forwarder.Forwarder{}
	for _, s := range []fwdSpec{
		{"patrons_outbox_forwarder", patronsPool, "patrons.outbox", "patrons.outbox_offsets", "patrons_outbox_forwarder"},
		{"catalog_outbox_forwarder", catalogPool, "catalog.outbox", "catalog.outbox_offsets", "catalog_outbox_forwarder"},
		{"loans_outbox_forwarder", loansPool, "loans.outbox", "loans.outbox_offsets", "loans_outbox_forwarder"},
		{"fines_outbox_forwarder", finesPool, "fines.outbox", "fines.outbox_offsets", "fines_outbox_forwarder"},
	} {
		fwd, fwdErr := newOutboxForwarder(s.name, s.pool, s.table, s.off, s.topic, jetPub, wmLogger)
		if fwdErr != nil {
			return fmt.Errorf("create forwarder %s: %w", s.name, fwdErr)
		}
		fwds = append(fwds, fwd)
	}

	// Build per-BC command buses and DLQ stores.
	catalogOutPub := outbox.NewSQLPublisher("catalog.outbox", "catalog_outbox_forwarder", wmLogger)
	catalogCmdBus, err := cqrsbus.NewCommandBus(catalogcqrs.ClassifyError)
	if err != nil {
		return err
	}
	if err := catalogcqrs.RegisterCommandHandlers(catalogCmdBus, catalogdb.NewAdapter(catalogPool, catalogOutPub)); err != nil {
		return err
	}

	loansOutPub := outbox.NewSQLPublisher("loans.outbox", "loans_outbox_forwarder", wmLogger)
	loansCmdBus, err := cqrsbus.NewCommandBus(loanscqrs.ClassifyError)
	if err != nil {
		return err
	}
	if err := loanscqrs.RegisterCommandHandlers(
		loansCmdBus,
		loansdb.NewCheckoutAdapter(loansPool, loansOutPub),
		loansdb.NewLoanAdapter(loansPool, loansOutPub),
		loansdb.NewPatronEligibilityAdapter(loansPool),
		loansdb.NewCopyAvailabilityAdapter(loansPool),
	); err != nil {
		return err
	}

	patronsOutPub := outbox.NewSQLPublisher("patrons.outbox", "patrons_outbox_forwarder", wmLogger)
	patronsCmdBus, err := cqrsbus.NewCommandBus(patronscqrs.ClassifyError)
	if err != nil {
		return err
	}
	if err := patronscqrs.RegisterAutoSuspendCommandHandler(patronsCmdBus, patronsdb.NewStatusAdapter(patronsPool, patronsOutPub)); err != nil {
		return err
	}

	finesOutPub := outbox.NewSQLPublisher("fines.outbox", "fines_outbox_forwarder", wmLogger)
	finesCmdBus, err := cqrsbus.NewCommandBus(finescqrs.ClassifyError)
	if err != nil {
		return err
	}
	if err := finescqrs.RegisterCommandHandlers(finesCmdBus, finesdb.NewAdapter(finesPool, finesOutPub)); err != nil {
		return err
	}

	auditCmdBus, err := cqrsbus.NewCommandBus(auditcqrs.ClassifyError)
	if err != nil {
		return err
	}
	if err := auditcqrs.RegisterCommandHandlers(auditCmdBus, auditdb.NewAdapter(auditPool)); err != nil {
		return err
	}

	patronsDLQ, err := dlqpostgres.New(dlqpostgres.WithEntriesTable("patrons.dlq_entries"), dlqpostgres.WithArchiveTable("patrons.dlq_archive"))
	if err != nil {
		return err
	}
	catalogDLQ, err := dlqpostgres.New(dlqpostgres.WithEntriesTable("catalog.dlq_entries"), dlqpostgres.WithArchiveTable("catalog.dlq_archive"))
	if err != nil {
		return err
	}
	loansDLQ, err := dlqpostgres.New(dlqpostgres.WithEntriesTable("loans.dlq_entries"), dlqpostgres.WithArchiveTable("loans.dlq_archive"))
	if err != nil {
		return err
	}
	finesDLQ, err := dlqpostgres.New(dlqpostgres.WithEntriesTable("fines.dlq_entries"), dlqpostgres.WithArchiveTable("fines.dlq_archive"))
	if err != nil {
		return err
	}
	auditDLQ, err := dlqpostgres.New(dlqpostgres.WithEntriesTable("audit.dlq_entries"), dlqpostgres.WithArchiveTable("audit.dlq_archive"))
	if err != nil {
		return err
	}

	consumerRouter, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return err
	}

	addConsumer := func(name, topic string, pool *pgxpool.Pool, q *dlqpostgres.DLQ, fn message.NoPublishHandlerFunc) error {
		sub, subErr := NewNATSSubscriber(natsURL, name, wmLogger)
		if subErr != nil {
			return fmt.Errorf("create subscriber %s: %w", name, subErr)
		}
		h := consumerRouter.AddConsumerHandler(name, topic, sub, fn)
		h.AddMiddleware(dlqhook.ConsumerMiddlewares(pool, q, name, topic, defaultConsumerMaxRetries)...)
		return nil
	}

	// Register independent durable consumer per subscription.
	subscriptions := []struct {
		name  string
		topic string
		pool  *pgxpool.Pool
		dlq   *dlqpostgres.DLQ
		fn    message.NoPublishHandlerFunc
	}{
		{"loans_patron_registered", patronspub.TopicPatronRegistered, loansPool, loansDLQ, loanssubs.NewPatronRegisteredHandler(loansCmdBus)},
		{"loans_patron_suspended", patronspub.TopicPatronSuspended, loansPool, loansDLQ, loanssubs.NewPatronSuspendedHandler(loansCmdBus)},
		{"loans_patron_reinstated", patronspub.TopicPatronReinstated, loansPool, loansDLQ, loanssubs.NewPatronReinstatedHandler(loansCmdBus)},
		{"loans_patron_data_erased", patronspub.TopicPatronDataErased, loansPool, loansDLQ, loanssubs.NewPatronDataErasedHandler(loansCmdBus)},
		{"loans_copy_registered", catalogpub.TopicCopyRegistered, loansPool, loansDLQ, loanssubs.NewCopyRegisteredHandler(loansCmdBus)},
		{"loans_copy_availability_changed", catalogpub.TopicCopyAvailabilityChanged, loansPool, loansDLQ, loanssubs.NewCopyAvailabilityChangedHandler(loansCmdBus)},
		{"catalog_copy_checked_out", loanspub.TopicCopyCheckedOut, catalogPool, catalogDLQ, catalogsubs.NewCopyCheckedOutHandler(catalogCmdBus)},
		{"catalog_copy_returned", loanspub.TopicCopyReturned, catalogPool, catalogDLQ, catalogsubs.NewCopyReturnedHandler(catalogCmdBus)},
		{"fines_copy_returned", loanspub.TopicCopyReturned, finesPool, finesDLQ, finessubs.NewCopyReturnedHandler(finesCmdBus)},
		{"patrons_fine_assessed", finespub.TopicFineAssessed, patronsPool, patronsDLQ, patronssubs.NewFineAssessedHandler(patronsCmdBus)},
		{"audit_copy_checked_out", loanspub.TopicCopyCheckedOut, auditPool, auditDLQ, auditsubs.NewCopyCheckedOutHandler(auditCmdBus)},
		{"audit_copy_returned", loanspub.TopicCopyReturned, auditPool, auditDLQ, auditsubs.NewCopyReturnedHandler(auditCmdBus)},
	}
	for _, s := range subscriptions {
		if err := addConsumer(s.name, s.topic, s.pool, s.dlq, s.fn); err != nil {
			return err
		}
	}

	g, gCtx := errgroup.WithContext(ctx)
	for _, fwd := range fwds {
		g.Go(func() error {
			return fwd.Run(gCtx)
		})
	}
	g.Go(func() error {
		return consumerRouter.Run(gCtx)
	})

	logger.Info("worker started", "forwarders", len(fwds), "consumers", len(subscriptions))
	err = g.Wait()
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func newOutboxForwarder(
	name string,
	pool *pgxpool.Pool,
	table, offsetsTable, outboxTopic string,
	pub message.Publisher,
	logger watermill.LoggerAdapter,
) (*forwarder.Forwarder, error) {
	sub, err := sql.NewSubscriber(
		sql.BeginnerFromPgx(pool),
		sql.SubscriberConfig{
			ConsumerGroup:    name,
			PollInterval:     100 * time.Millisecond,
			ResendInterval:   500 * time.Millisecond,
			SchemaAdapter:    outbox.NewOutboxSchema(table),
			OffsetsAdapter:   outbox.NewOffsetAdapter(offsetsTable),
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, err
	}
	return forwarder.NewForwarder(sub, pub, logger, forwarder.Config{
		ForwarderTopic: outboxTopic,
	})
}

// NewNATSPublisher creates a JetStream publisher using NATSMarshaler (raw bytes + headers).
func NewNATSPublisher(natsURL string, logger watermill.LoggerAdapter) (message.Publisher, error) {
	return wmNats.NewPublisher(wmNats.PublisherConfig{
		URL:         natsURL,
		NatsOptions: []nats.Option{nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1), nats.ReconnectWait(500 * time.Millisecond)},
		Marshaler:   &wmNats.NATSMarshaler{},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision: false,
			TrackMsgID:    true,
		},
	}, logger)
}

// NewNATSSubscriber creates an isolated durable JetStream subscriber bound to consumerName.
func NewNATSSubscriber(natsURL, consumerName string, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return wmNats.NewSubscriber(wmNats.SubscriberConfig{
		URL:              natsURL,
		QueueGroupPrefix: consumerName,
		SubscribersCount: 1,
		CloseTimeout:     10 * time.Second,
		AckWaitTimeout:   30 * time.Second,
		SubscribeTimeout: 10 * time.Second,
		NatsOptions:      []nats.Option{nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1), nats.ReconnectWait(500 * time.Millisecond)},
		Unmarshaler:      &wmNats.NATSMarshaler{},
		JetStream: wmNats.JetStreamConfig{
			AutoProvision: false,
			DurablePrefix: consumerName,
			DurableCalculator: func(prefix, _ string) string {
				return prefix
			},
			SubscribeOptions: []nats.SubOpt{
				nats.DeliverAll(),
				nats.ManualAck(),
			},
		},
	}, logger)
}
