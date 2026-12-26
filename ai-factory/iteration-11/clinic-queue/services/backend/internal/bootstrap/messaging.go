package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	consultmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	consultsub "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	consultevents "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
	receptionmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	receptionsub "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/subscribers"
	receptionevents "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

func buildMessagingRunner(
	cfg Config,
	pool *pgxpool.Pool,
	rCmdBus *command.Bus,
	cCmdBus *command.Bus,
	logger *slog.Logger,
) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		wmLogger := watermill.NewSlogLogger(logger)

		nc, err := nats.Connect(cfg.NATSURL, nats.MaxReconnects(-1), nats.ReconnectWait(500*time.Millisecond))
		if err != nil {
			return fmt.Errorf("connect nats: %w", err)
		}
		defer nc.Close()

		js, err := nc.JetStream()
		if err != nil {
			return fmt.Errorf("init jetstream: %w", err)
		}
		// Ensure streams exist for each integration contract subject.
		streams := map[string][]string{
			"RECEPTION_EVENTS": {
				receptionevents.TopicPatientCalled,
				receptionevents.TopicPatientErased,
			},
			"CONSULTATIONS_EVENTS": {
				consultevents.TopicConsultationCompleted,
			},
			"CLINIC_DLQ": {
				"clinic.dlq.>",
			},
		}
		for name, subjects := range streams {
			if _, err := js.AddStream(&nats.StreamConfig{
				Name:     name,
				Subjects: subjects,
			}); err != nil && err != nats.ErrStreamNameAlreadyInUse {
				// Ignore benign stream already exists errors on restart.
				if _, infoErr := js.StreamInfo(name); infoErr != nil {
					return fmt.Errorf("create jetstream stream %s: %w", name, err)
				}
			}
		}

		pub, err := wmNats.NewPublisher(wmNats.PublisherConfig{
			URL:       cfg.NATSURL,
			Marshaler: &wmNats.JSONMarshaler{},
			JetStream: wmNats.JetStreamConfig{
				AutoProvision: false,
				TrackMsgID:    true,
			},
		}, wmLogger)
		if err != nil {
			return fmt.Errorf("create nats publisher: %w", err)
		}
		defer func() { _ = pub.Close() }()

		newSub := func(durable string) (*wmNats.Subscriber, error) {
			return wmNats.NewSubscriber(wmNats.SubscriberConfig{
				URL:              cfg.NATSURL,
				QueueGroupPrefix: durable,
				SubscribersCount: 1,
				CloseTimeout:     5 * time.Second,
				AckWaitTimeout:   10 * time.Second,
				SubscribeTimeout: 10 * time.Second,
				Unmarshaler:      &wmNats.JSONMarshaler{},
				JetStream: wmNats.JetStreamConfig{
					AutoProvision: false,
					DurablePrefix: durable,
				},
			}, wmLogger)
		}

		rCompletedSub, err := newSub("reception-consultation-completed")
		if err != nil {
			return err
		}
		cCalledSub, err := newSub("consultations-patient-called")
		if err != nil {
			return err
		}
		cErasedSub, err := newSub("consultations-patient-erased")
		if err != nil {
			return err
		}

		router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
		if err != nil {
			return err
		}

		// Scope retry + poison DLQ per subscriber handler (outermost-first).
		poisonMW, err := middleware.PoisonQueue(pub, "clinic.dlq.poison")
		if err != nil {
			return err
		}
		retryMW := middleware.Retry{
			MaxRetries:      3,
			InitialInterval: 100 * time.Millisecond,
			Logger:          wmLogger,
		}.Middleware

		addHandler := func(name, topic string, sub message.Subscriber, fn message.NoPublishHandlerFunc) {
			h := router.AddConsumerHandler(name, topic, sub, fn)
			h.AddMiddleware(poisonMW, retryMW, middleware.Recoverer)
		}

		addHandler(
			"reception.consultation_completed",
			consultevents.TopicConsultationCompleted,
			rCompletedSub,
			receptionsub.NewConsultationCompletedHandler(rCmdBus).Handle,
		)
		addHandler(
			"consultations.patient_called",
			receptionevents.TopicPatientCalled,
			cCalledSub,
			consultsub.NewPatientCalledHandler(cCmdBus).Handle,
		)
		addHandler(
			"consultations.patient_erased",
			receptionevents.TopicPatientErased,
			cErasedSub,
			consultsub.NewPatientErasedHandler(pool, cCmdBus).Handle,
		)

		rFwd := receptionmsg.NewOutboxForwarder(pool, pub, logger)
		cFwd := consultmsg.NewOutboxForwarder(pool, pub, logger)

		errCh := make(chan error, 3)
		go func() { errCh <- router.Run(ctx) }()
		go func() { errCh <- rFwd.Run(ctx) }()
		go func() { errCh <- cFwd.Run(ctx) }()

		select {
		case <-ctx.Done():
			_ = router.Close()
			return nil
		case err := <-errCh:
			_ = router.Close()
			return err
		}
	}
}
