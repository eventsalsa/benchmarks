package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/nats-io/nats.go"
	"golang.org/x/sync/errgroup"

	"eventsalsa.dev/cqrs/command"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	consub "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	recsub "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/subscribers"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/example/clinic-queue/services/backend/internal/config"
)

const (
	// StreamName is the JetStream stream backing reception integration contracts.
	StreamName = "RECEPTION_EVENTS"
	// ConsultationsStreamName is the JetStream stream backing consultations integration contracts.
	ConsultationsStreamName = "CONSULTATIONS_EVENTS"
)

// Workers supervises both isolated outbox forwarders and all durable JetStream consumers.
type Workers struct {
	receptionForwarder     *forwarder.Forwarder
	consultationsForwarder *forwarder.Forwarder
	consumerRouter         *message.Router
	publisher              *watermillnats.Publisher
	patientCalledV2        *watermillnats.Subscriber
	patientCalledV1        *watermillnats.Subscriber
	patientErased          *watermillnats.Subscriber
	referralRequested      *watermillnats.Subscriber
}

// EnsureJetStreamStream creates the RECEPTION_EVENTS and CONSULTATIONS_EVENTS JetStream streams if missing.
func EnsureJetStreamStream(natsURL string) error {
	nc, err := nats.Connect(natsURL, nats.Name("clinic-queue-provisioner"), nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect nats for stream provisioning: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("acquire jetstream context: %w", err)
	}
	streams := []struct {
		name     string
		subjects []string
	}{
		{name: StreamName, subjects: []string{"reception.integration.>"}},
		{name: ConsultationsStreamName, subjects: []string{"consultations.integration.>"}},
	}
	for _, st := range streams {
		if _, err := js.StreamInfo(st.name); err == nil {
			continue
		} else if !errors.Is(err, nats.ErrStreamNotFound) {
			return fmt.Errorf("inspect jetstream stream %s: %w", st.name, err)
		}
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     st.name,
			Subjects: st.subjects,
			Storage:  nats.FileStorage,
			MaxAge:   7 * 24 * time.Hour,
		})
		if err != nil {
			return fmt.Errorf("create jetstream stream %s: %w", st.name, err)
		}
	}
	return nil
}

// NewWorkers creates the isolated forwarders and independent durable JetStream subscriptions.
func NewWorkers(
	cfg config.ServerConfig,
	pools *Pools,
	cmdBus *command.Bus,
	logger watermill.LoggerAdapter,
) (*Workers, error) {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	natsURL := cfg.NATSURL.Expose()
	if err := EnsureJetStreamStream(natsURL); err != nil {
		return nil, err
	}

	pub, err := watermillnats.NewPublisher(watermillnats.PublisherConfig{
		URL:       natsURL,
		Marshaler: &watermillnats.NATSMarshaler{},
		JetStream: watermillnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			TrackMsgID:    true,
		},
	}, logger)
	if err != nil {
		return nil, fmt.Errorf("create nats jetstream publisher: %w", err)
	}

	closePub := func() { _ = pub.Close() }

	recFwd, err := recmsg.NewForwarder(pools.ReceptionWorker, pub, logger)
	if err != nil {
		closePub()
		return nil, err
	}
	conFwd, err := conmsg.NewForwarder(pools.ConsultationsWorker, pub, logger)
	if err != nil {
		closePub()
		return nil, err
	}

	conDLQ, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable("consultations.dlq_entries"),
		dlqpostgres.WithArchiveTable("consultations.dlq_archive"),
	)
	if err != nil {
		closePub()
		return nil, fmt.Errorf("create consultations dlq: %w", err)
	}
	recDLQ, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable("reception.dlq_entries"),
		dlqpostgres.WithArchiveTable("reception.dlq_archive"),
	)
	if err != nil {
		closePub()
		return nil, fmt.Errorf("create reception dlq: %w", err)
	}

	calledV2Sub, err := newDurableSubscriber(natsURL, "consultations_patient_called_v2", logger)
	if err != nil {
		closePub()
		return nil, err
	}
	calledV1Sub, err := newDurableSubscriber(natsURL, "consultations_patient_called_v1", logger)
	if err != nil {
		_ = calledV2Sub.Close()
		closePub()
		return nil, err
	}
	erasedSub, err := newDurableSubscriber(natsURL, "consultations_patient_erased_v1", logger)
	if err != nil {
		_ = calledV1Sub.Close()
		_ = calledV2Sub.Close()
		closePub()
		return nil, err
	}
	refSub, err := newDurableSubscriber(natsURL, "reception_referral_requested_v1", logger)
	if err != nil {
		_ = erasedSub.Close()
		_ = calledV1Sub.Close()
		_ = calledV2Sub.Close()
		closePub()
		return nil, err
	}

	router, err := message.NewRouter(message.RouterConfig{}, logger)
	if err != nil {
		_ = refSub.Close()
		_ = erasedSub.Close()
		_ = calledV1Sub.Close()
		_ = calledV2Sub.Close()
		closePub()
		return nil, err
	}

	const maxRetries = 3
	calledV2Handler := consub.NewPatientCalledV2Handler(cmdBus)
	hCalledV2 := router.AddConsumerHandler(
		"consultations_intake_patient_called_v2",
		recpublic.TopicPatientCalledV2,
		calledV2Sub,
		calledV2Handler.Handle,
	)
	hCalledV2.AddMiddleware(
		consub.NewDLQMiddleware(pools.ConsultationsWorker, conDLQ, "consultations.patient_called.v2", recpublic.TopicPatientCalledV2, maxRetries),
		consub.NewBoundedRetryMiddleware(maxRetries),
		middleware.Recoverer,
	)

	calledV1Handler := consub.NewPatientCalledHandler(cmdBus)
	hCalledV1 := router.AddConsumerHandler(
		"consultations_intake_patient_called_v1",
		recpublic.TopicPatientCalledV1,
		calledV1Sub,
		calledV1Handler.Handle,
	)
	hCalledV1.AddMiddleware(
		consub.NewDLQMiddleware(pools.ConsultationsWorker, conDLQ, "consultations.patient_called.v1", recpublic.TopicPatientCalledV1, maxRetries),
		consub.NewBoundedRetryMiddleware(maxRetries),
		middleware.Recoverer,
	)

	erasedHandler := consub.NewPatientErasedHandler(cmdBus)
	hErased := router.AddConsumerHandler(
		"consultations_erasure_patient_erased_v1",
		recpublic.TopicPatientErasedV1,
		erasedSub,
		erasedHandler.Handle,
	)
	hErased.AddMiddleware(
		consub.NewDLQMiddleware(pools.ConsultationsWorker, conDLQ, "consultations.patient_erased.v1", recpublic.TopicPatientErasedV1, maxRetries),
		consub.NewBoundedRetryMiddleware(maxRetries),
		middleware.Recoverer,
	)

	refHandler := recsub.NewReferralRequestedHandler(cmdBus)
	hRef := router.AddConsumerHandler(
		"reception_referral_requested_v1",
		conpublic.TopicReferralRequestedV1,
		refSub,
		refHandler.Handle,
	)
	hRef.AddMiddleware(
		recsub.NewDLQMiddleware(pools.ReceptionWorker, recDLQ, "reception.referral_requested.v1", conpublic.TopicReferralRequestedV1, maxRetries),
		recsub.NewBoundedRetryMiddleware(maxRetries),
		middleware.Recoverer,
	)

	return &Workers{
		receptionForwarder:     recFwd,
		consultationsForwarder: conFwd,
		consumerRouter:         router,
		publisher:              pub,
		patientCalledV2:        calledV2Sub,
		patientCalledV1:        calledV1Sub,
		patientErased:          erasedSub,
		referralRequested:      refSub,
	}, nil
}

// Run supervises both isolated outbox forwarders and the consumer router together;
// a fatal error in any loop cancels its siblings immediately.
func (w *Workers) Run(ctx context.Context) error {
	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return w.receptionForwarder.Run(gCtx)
	})
	g.Go(func() error {
		return w.consultationsForwarder.Run(gCtx)
	})
	g.Go(func() error {
		return w.consumerRouter.Run(gCtx)
	})
	return g.Wait()
}

// Close releases broker connections cleanly.
func (w *Workers) Close() error {
	var errs []error
	if err := w.consumerRouter.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.receptionForwarder.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.consultationsForwarder.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.patientCalledV2.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.patientCalledV1.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.patientErased.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.referralRequested.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := w.publisher.Close(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func newDurableSubscriber(natsURL, durableName string, logger watermill.LoggerAdapter) (*watermillnats.Subscriber, error) {
	return watermillnats.NewSubscriber(watermillnats.SubscriberConfig{
		URL:              natsURL,
		QueueGroupPrefix: durableName,
		SubscribersCount: 1,
		CloseTimeout:     10 * time.Second,
		AckWaitTimeout:   30 * time.Second,
		SubscribeTimeout: 10 * time.Second,
		Unmarshaler:      &watermillnats.NATSMarshaler{},
		JetStream: watermillnats.JetStreamConfig{
			Disabled:      false,
			AutoProvision: false,
			DurablePrefix: durableName,
			DurableCalculator: func(prefix, topic string) string {
				return prefix + "_" + strings.ReplaceAll(topic, ".", "_")
			},
			SubscribeOptions: []nats.SubOpt{
				nats.DeliverAll(),
				nats.ManualAck(),
				nats.AckExplicit(),
			},
		},
	}, logger)
}
