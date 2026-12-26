package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill"
	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	wmsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	auditsubs "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"
	catsubs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	finessubs "github.com/example/library-loans/services/backend/internal/component/fines/infra/subscribers"
	fineseventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	lendingeventsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	patsubs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/subscribers"
)

const (
	StreamName  = "LIBRARY_EVENTS"
	PoisonTopic = "infrastructure.poison"
)

func EnsureJetStream(natsURL string) error {
	nc, err := nats.Connect(natsURL, nats.Name("library-loans-provision"))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("jetstream context: %w", err)
	}
	_, err = js.StreamInfo(StreamName)
	if err == nil {
		return nil
	}
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     StreamName,
		Subjects: []string{"patrons.integration.>", "lending.integration.>", "fines.integration.>"},
		Storage:  nats.FileStorage,
	})
	if err != nil && !errors.Is(err, nats.ErrStreamNameAlreadyInUse) {
		return fmt.Errorf("add jetstream stream %s: %w", StreamName, err)
	}
	return nil
}

type PoisonPublisher struct {
	pool *pgxpool.Pool
}

func (p *PoisonPublisher) Publish(_ string, messages ...*message.Message) error {
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		metaBytes, _ := json.Marshal(msg.Metadata)
		reason := msg.Metadata.Get(middleware.ReasonForPoisonedKey)
		srcTopic := msg.Metadata.Get(middleware.PoisonedTopicKey)
		_, err := p.pool.Exec(context.Background(), `
			INSERT INTO infrastructure.poison_messages (source_topic, message_uuid, payload, metadata, reason)
			VALUES ($1, $2, $3, $4::jsonb, $5)
		`, srcTopic, msg.UUID, []byte(msg.Payload), string(metaBytes), reason)
		if err != nil {
			return fmt.Errorf("persist poison message: %w", err)
		}
	}
	return nil
}

func (p *PoisonPublisher) Close() error { return nil }

func newNATSPublisher(natsURL string, logger watermill.LoggerAdapter) (message.Publisher, error) {
	return wmnats.NewPublisher(wmnats.PublisherConfig{
		URL: natsURL,
		JetStream: wmnats.JetStreamConfig{
			AutoProvision: false,
			TrackMsgID:    true,
		},
		Marshaler: &wmnats.NATSMarshaler{},
	}, logger)
}

func newNATSSubscriber(natsURL, durable string, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              natsURL,
		QueueGroupPrefix: durable,
		Unmarshaler:      &wmnats.NATSMarshaler{},
		JetStream: wmnats.JetStreamConfig{
			AutoProvision: false,
			DurablePrefix: durable,
			SubscribeOptions: []nats.SubOpt{
				nats.BindStream(StreamName),
				nats.DeliverAll(),
				nats.ManualAck(),
			},
		},
	}, logger)
}

// RunWorker supervises the SQL outbox forwarder and NATS JetStream subscriber router together.
func RunWorker(ctx context.Context, cfg Config, pool *pgxpool.Pool, app *App, logger watermill.LoggerAdapter) error {
	if err := EnsureJetStream(cfg.NATSURL); err != nil {
		return err
	}

	outboxSub, err := wmsql.NewSubscriber(
		wmsql.BeginnerFromPgx(pool),
		wmsql.SubscriberConfig{
			SchemaAdapter:    NewOutboxSchemaAdapter(),
			OffsetsAdapter:   NewOutboxOffsetsAdapter(),
			InitializeSchema: false,
			PollInterval:     100 * time.Millisecond,
		},
		logger,
	)
	if err != nil {
		return fmt.Errorf("new outbox subscriber: %w", err)
	}
	natsPub, err := newNATSPublisher(cfg.NATSURL, logger)
	if err != nil {
		return fmt.Errorf("new nats publisher: %w", err)
	}
	defer func() { _ = natsPub.Close() }()

	fwd, err := forwarder.NewForwarder(outboxSub, natsPub, logger, forwarder.Config{
		ForwarderTopic: OutboxTopic,
		Router:         nil,
	})
	if err != nil {
		return fmt.Errorf("new forwarder: %w", err)
	}

	consumerRouter, err := message.NewRouter(message.RouterConfig{}, logger)
	if err != nil {
		return fmt.Errorf("new consumer router: %w", err)
	}

	poisonPub := &PoisonPublisher{pool: pool}
	poisonMW, err := middleware.PoisonQueueWithFilter(poisonPub, PoisonTopic, func(err error) bool {
		return err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	})
	if err != nil {
		return fmt.Errorf("new poison middleware: %w", err)
	}
	retryMW := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 100 * time.Millisecond,
		MaxInterval:     1 * time.Second,
		ShouldRetry: func(params middleware.RetryParams) bool {
			err := params.Err
			return err != nil &&
				!errors.Is(err, context.Canceled) &&
				!errors.Is(err, context.DeadlineExceeded) &&
				!command.IsRejected(err)
		},
		Logger: logger,
	}

	addSub := func(name, durable, topic string, fn message.NoPublishHandlerFunc) error {
		sub, err := newNATSSubscriber(cfg.NATSURL, durable, logger)
		if err != nil {
			return fmt.Errorf("new subscriber %s: %w", name, err)
		}
		h := consumerRouter.AddConsumerHandler(name, topic, sub, fn)
		// Scope poison/retry/recoverer strictly per subscriber handler (never globally around forwarder).
		h.AddMiddleware(poisonMW, retryMW.Middleware, middleware.Recoverer)
		return nil
	}

	catalogCheckedOut := catsubs.HandleCopyCheckedOut(app.CommandBus)
	catalogReturned := catsubs.HandleCopyReturned(app.CommandBus)
	catalogOrdered := func(msg *message.Message) error {
		switch msg.Metadata.Get(messaging.MetaType) {
		case "CopyCheckedOut":
			return catalogCheckedOut(msg)
		case "CopyReturned":
			return catalogReturned(msg)
		default:
			return fmt.Errorf("catalog-lending-events: unexpected message type %q", msg.Metadata.Get(messaging.MetaType))
		}
	}
	// Single ordered durable consumer prevents checkout/return races inside catalog.
	if err := addSub("catalog.lending_events", "catalog-lending-events", "lending.integration.>", catalogOrdered); err != nil {
		return err
	}
	if err := addSub("fines.copy_returned", "fines-returned", lendingeventsv1.TopicCopyReturned, finessubs.HandleCopyReturned(app.CommandBus)); err != nil {
		return err
	}
	if err := addSub("audit.copy_returned", "audit-returned", lendingeventsv1.TopicCopyReturned, auditsubs.HandleCopyReturned(app.CommandBus)); err != nil {
		return err
	}
	if err := addSub("patrons.late_fee_assessed", "patrons-fine-events", fineseventsv1.TopicLateFeeAssessed, patsubs.HandleLateFeeAssessed(app.CommandBus, app.QueryBus)); err != nil {
		return err
	}

	errCh := make(chan error, 2)
	go func() {
		errCh <- fwd.Run(ctx)
	}()
	go func() {
		errCh <- consumerRouter.Run(ctx)
	}()

	select {
	case <-ctx.Done():
		_ = fwd.Close()
		_ = consumerRouter.Close()
		return nil
	case err := <-errCh:
		_ = fwd.Close()
		_ = consumerRouter.Close()
		return err
	}
}
