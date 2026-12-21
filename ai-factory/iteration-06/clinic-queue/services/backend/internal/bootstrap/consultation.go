package bootstrap

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	consultationcqrs "clinicqueue/internal/component/consultation/infra/cqrs"
	consultationmessaging "clinicqueue/internal/component/consultation/infra/messaging"
	consultationpersistence "clinicqueue/internal/component/consultation/infra/persistence"
	consultationprojections "clinicqueue/internal/component/consultation/infra/projections"
	consultationsubscribers "clinicqueue/internal/component/consultation/infra/subscribers"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
	receptionevents "clinicqueue/internal/component/reception/public/events"
)

type consultationWiring struct {
	rawStore *storepostgres.Store
	codec    *consultationpersistence.EventCodec
	repo     *consultationpersistence.ConsultationRepository
	router   *message.Router
	daemon   *consumer.Daemon
}

func wireConsultation(
	opts Options,
	pool *pgxpool.Pool,
	enc *Encryption,
	cmdBus *command.Bus,
	queryBus *query.Bus,
	broker *gochannel.GoChannel,
) (*consultationWiring, error) {
	rawStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("consultation.events"),
		storepostgres.WithStreamHeadsTable("consultation.stream_heads"),
	))
	eventStore := wrapEventStore(opts, "consultation", rawStore)
	snapshotStore := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("consultation.snapshots"),
	))

	codec, err := consultationpersistence.NewEventCodec(consultationpersistence.CodecDeps{
		Keys: enc.Keys,
		Env:  enc.Env,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: consultation event codec: %w", err)
	}

	summaries := consultationprojections.NewConsultationSummariesProjection(enc.Keys, enc.Env)
	summariesWrapped := wrapInlineProjection(opts, "consultation", summaries)

	repo, err := consultationpersistence.NewConsultationRepository(
		pool, eventStore, snapshotStore, enc.Keys, enc.Env,
		[]cqrspostgres.Projection{summariesWrapped},
	)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: consultation repository: %w", err)
	}

	if err := command.Register(cmdBus, consultationcqrs.NewRecordClinicalNotesHandler(repo)); err != nil {
		return nil, err
	}
	if err := command.Register(cmdBus, consultationcqrs.NewOpenConsultationHandler(repo)); err != nil {
		return nil, err
	}

	getConsultation := consultationcqrs.NewGetConsultationHandler(pool, enc.Keys, enc.Env)
	if err := query.Register(queryBus, query.Func[*consultationqueries.GetConsultation, *consultationqueries.GetConsultationResponse](
		getConsultation.Handle,
	)); err != nil {
		return nil, err
	}

	subscriber := consultationsubscribers.NewPatientCalledSubscriber(cmdBus)
	router, err := consultationmessaging.NewRouter(consultationmessaging.RouterConfig{
		Publisher:   broker,
		Subscriber:  broker,
		Logger:      watermill.NopLogger{},
		Topic:       receptionevents.PatientCalledV1Topic,
		HandlerName: "ConsultationPatientCalledSubscriber",
		Handler:     subscriber.Handle,
		Wrap:        opts.WrapSubscriberHandler,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: consultation router: %w", err)
	}

	daemon := consumer.New(
		pool,
		rawStore,
		consumer.NewRegistry(),
		consumerDaemonOptions(opts.Config, "consultation")...,
	)
	return &consultationWiring{
		rawStore: rawStore,
		codec:    codec,
		repo:     repo,
		router:   router,
		daemon:   daemon,
	}, nil
}
