package messaging

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption/envelope"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	conssubscribers "clinicqueue.dev/backend/internal/component/consultation/infra/subscribers"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

type RouterConfig struct {
	WrapSubscriberHandler func(topic string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc
}

type Router struct {
	rawPublisher    *gochannel.GoChannel
	router          *message.Router
	poisonStore     *PoisonStore
	poisonPublisher *PoisonPublisher
	poisonReplayer  *PoisonReplayer
}

func NewRouter(consultationBus *command.Bus, transit *envelope.Envelope, pool *pgxpool.Pool, cfg RouterConfig) (*Router, error) {
	rawPublisher := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer:            1024,
		BlockPublishUntilSubscriberAck: true,
	}, watermill.NopLogger{})
	poisonStore := NewPoisonStore(pool)
	poisonPublisher := NewPoisonPublisher(poisonStore, rawPublisher)

	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, watermill.NopLogger{})
	if err != nil {
		_ = rawPublisher.Close()
		return nil, fmt.Errorf("create watermill router: %w", err)
	}

	registeredSubscriber := conssubscribers.NewPatientRegisteredSubscriber(consultationBus, transit)
	erasedSubscriber := conssubscribers.NewPatientErasedSubscriber(consultationBus)
	registeredHandler := message.NoPublishHandlerFunc(registeredSubscriber.Handle)
	erasedHandler := message.NoPublishHandlerFunc(erasedSubscriber.Handle)
	if cfg.WrapSubscriberHandler != nil {
		registeredHandler = cfg.WrapSubscriberHandler(events.PatientRegisteredTopic, registeredHandler)
		erasedHandler = cfg.WrapSubscriberHandler(events.PatientErasedTopic, erasedHandler)
	}
	router.AddConsumerHandler("consultation.patient_registered_subscriber", events.PatientRegisteredTopic, rawPublisher, registeredHandler)
	router.AddConsumerHandler("consultation.patient_erased_subscriber", events.PatientErasedTopic, rawPublisher, erasedHandler)

	if err := addRouterMiddleware(router, poisonPublisher); err != nil {
		_ = rawPublisher.Close()
		return nil, err
	}
	return &Router{
		rawPublisher:    rawPublisher,
		router:          router,
		poisonStore:     poisonStore,
		poisonPublisher: poisonPublisher,
		poisonReplayer:  NewPoisonReplayer(poisonStore, rawPublisher),
	}, nil
}

func (r *Router) RawPublisher() *gochannel.GoChannel {
	return r.rawPublisher
}

func (r *Router) PoisonPublisher() message.Publisher {
	return r.poisonPublisher
}

func (r *Router) PoisonStore() *PoisonStore {
	return r.poisonStore
}

func (r *Router) PoisonReplayer() *PoisonReplayer {
	return r.poisonReplayer
}

func (r *Router) Run(ctx context.Context) error {
	return r.router.Run(ctx)
}

func (r *Router) Running() <-chan struct{} {
	return r.router.Running()
}

func (r *Router) Close() error {
	return r.router.Close()
}
