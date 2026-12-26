package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/nats-io/nats.go"

	"eventsalsa.dev/cqrs/command"

	auditsub "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"
	catalogsub "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	finessub "github.com/example/library-loans/services/backend/internal/component/fines/infra/subscribers"
	loanssub "github.com/example/library-loans/services/backend/internal/component/loans/infra/subscribers"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
)

const (
	JetStreamStreamName = "LIBRARY_LOANS"
	PoisonTopic         = "library_loans.poison"
)

func ensureJetStream(natsURL string) error {
	nc, err := nats.Connect(natsURL, nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("jetstream context: %w", err)
	}
	subjects := []string{
		"patrons.integration.>",
		"catalog.integration.>",
		"loans.integration.>",
		"fines.integration.>",
		PoisonTopic,
	}
	_, err = js.StreamInfo(JetStreamStreamName)
	if err == nats.ErrStreamNotFound {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     JetStreamStreamName,
			Subjects: subjects,
			Storage:  nats.FileStorage,
		})
		if err != nil {
			return fmt.Errorf("create jetstream stream: %w", err)
		}
		return nil
	}
	return err
}

func newNATSPublisher(natsURL string, logger watermill.LoggerAdapter) (message.Publisher, error) {
	return wmnats.NewPublisher(wmnats.PublisherConfig{
		URL:       natsURL,
		Marshaler: &wmnats.JSONMarshaler{},
		JetStream: wmnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
		},
	}, logger)
}

func newNATSSubscriber(natsURL, queueGroup string, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              natsURL,
		QueueGroupPrefix: queueGroup,
		SubscribersCount: 1,
		CloseTimeout:     10 * time.Second,
		AckWaitTimeout:   15 * time.Second,
		SubscribeTimeout: 10 * time.Second,
		Unmarshaler:      &wmnats.JSONMarshaler{},
		JetStream: wmnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			DurablePrefix: queueGroup,
			SubscribeOptions: []nats.SubOpt{
				nats.DeliverAll(),
				nats.ManualAck(),
			},
		},
	}, logger)
}

func RunWorker(ctx context.Context, cfg Config, logger *slog.Logger) error {
	pool, err := OpenPool(ctx, cfg.DatabaseURL, 10)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := RunMigrations(ctx, pool); err != nil {
		return err
	}

	if err := ensureJetStream(cfg.NatsURL); err != nil {
		return err
	}

	enc, err := NewEncryption(cfg)
	if err != nil {
		return err
	}

	wmLogger := watermill.NewSlogLogger(logger)
	buses, err := NewBuses(pool, enc, wmLogger)
	if err != nil {
		return err
	}

	natsPub, err := newNATSPublisher(cfg.NatsURL, wmLogger)
	if err != nil {
		return fmt.Errorf("new nats publisher: %w", err)
	}
	defer func() { _ = natsPub.Close() }()

	// Dedicated Router for SQL outbox forwarder (isolated from poison/retry middleware).
	sqlSub, err := sql.NewSubscriber(sql.BeginnerFromPgx(pool), sql.SubscriberConfig{
		ConsumerGroup:    ForwarderConsumerGroup,
		SchemaAdapter:    OutboxSchemaAdapter(),
		OffsetsAdapter:   OutboxOffsetsAdapter(),
		InitializeSchema: false,
		PollInterval:     100 * time.Millisecond,
		ResendInterval:   1 * time.Second,
	}, wmLogger)
	if err != nil {
		return fmt.Errorf("new sql outbox subscriber: %w", err)
	}

	fwd, err := forwarder.NewForwarder(sqlSub, natsPub, wmLogger, forwarder.Config{
		ForwarderTopic: OutboxTopic,
	})
	if err != nil {
		return fmt.Errorf("new outbox forwarder: %w", err)
	}

	// Separate consumer Router for cross-BC Inbound ACL subscribers.
	consumerRouter, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return fmt.Errorf("new consumer router: %w", err)
	}

	poisonMW, err := middleware.PoisonQueueWithFilter(natsPub, PoisonTopic, func(err error) bool {
		return command.IsRejected(err)
	})
	if err != nil {
		return fmt.Errorf("new poison queue middleware: %w", err)
	}
	retryMW := middleware.Retry{
		MaxRetries:      4,
		InitialInterval: 100 * time.Millisecond,
		MaxInterval:     2 * time.Second,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if params.Err == context.Canceled || params.Err == context.DeadlineExceeded {
				return false
			}
			return !command.IsRejected(params.Err)
		},
		Logger: wmLogger,
	}

	addHandler := func(name, topic string, fn message.NoPublishHandlerFunc) error {
		sub, err := newNATSSubscriber(cfg.NatsURL, name, wmLogger)
		if err != nil {
			return fmt.Errorf("subscriber %s: %w", name, err)
		}
		h := consumerRouter.AddConsumerHandler(name, topic, sub, fn)
		h.AddMiddleware(poisonMW, retryMW.Middleware, middleware.Recoverer)
		return nil
	}

	handlers := []struct {
		name  string
		topic string
		fn    message.NoPublishHandlerFunc
	}{
		// loans sync from patrons
		{"loans_on_patron_registered", patronspub.TopicPatronRegistered, loanssub.OnPatronStatus(buses.Command)},
		{"loans_on_patron_suspended", patronspub.TopicPatronSuspended, loanssub.OnPatronStatus(buses.Command)},
		{"loans_on_patron_reactivated", patronspub.TopicPatronReactivated, loanssub.OnPatronStatus(buses.Command)},
		{"loans_on_patron_erased", patronspub.TopicPatronErased, loanssub.OnPatronStatus(buses.Command)},
		// loans sync from catalog
		{"loans_on_copy_added", catalogpub.TopicCopyAdded, loanssub.OnCopyStatus(buses.Command)},
		{"loans_on_copy_restocked", catalogpub.TopicCopyRestocked, loanssub.OnCopyStatus(buses.Command)},
		{"loans_on_copy_quarantined", catalogpub.TopicCopyQuarantined, loanssub.OnCopyStatus(buses.Command)},
		{"loans_on_copy_retired", catalogpub.TopicCopyRetired, loanssub.OnCopyStatus(buses.Command)},
		// catalog reactions to loans
		{"catalog_on_copy_checked_out", loanspub.TopicCopyCheckedOut, catalogsub.OnCopyCheckedOut(buses.Command)},
		{"catalog_on_copy_returned_intact", loanspub.TopicCopyReturnedIntact, catalogsub.OnCopyReturnedIntact(buses.Command)},
		{"catalog_on_copy_returned_damaged", loanspub.TopicCopyReturnedDamaged, catalogsub.OnCopyReturnedDamaged(buses.Command)},
		// fines reactions to loans
		{"fines_on_late_fee_incurred", loanspub.TopicLoanLateFeeIncurred, finessub.OnLoanLateFeeIncurred(buses.Command)},
		// audit reactions to loans
		{"audit_on_copy_checked_out", loanspub.TopicCopyCheckedOut, auditsub.OnCopyCheckedOut(buses.Command)},
		{"audit_on_copy_returned_intact", loanspub.TopicCopyReturnedIntact, auditsub.OnCopyReturned(buses.Command)},
		{"audit_on_copy_returned_damaged", loanspub.TopicCopyReturnedDamaged, auditsub.OnCopyReturned(buses.Command)},
		{"audit_on_late_fee_incurred", loanspub.TopicLoanLateFeeIncurred, auditsub.OnLoanLateFeeIncurred(buses.Command)},
	}
	for _, h := range handlers {
		if err := addHandler(h.name, h.topic, h.fn); err != nil {
			return err
		}
	}

	errCh := make(chan error, 2)
	go func() {
		logger.Info("outbox forwarder starting")
		errCh <- fwd.Run(ctx)
	}()
	go func() {
		logger.Info("consumer router starting")
		errCh <- consumerRouter.Run(ctx)
	}()

	<-ctx.Done()
	_ = consumerRouter.Close()
	_ = fwd.Close()
	logger.Info("worker stopped")
	return nil
}
