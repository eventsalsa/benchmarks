package bootstrap

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	receptioncqrs "clinicqueue/internal/component/reception/infra/cqrs"
	receptionmessaging "clinicqueue/internal/component/reception/infra/messaging"
	receptionpersistence "clinicqueue/internal/component/reception/infra/persistence"
	receptionprojections "clinicqueue/internal/component/reception/infra/projections"
	receptionreactors "clinicqueue/internal/component/reception/infra/reactors"
	receptionevents "clinicqueue/internal/component/reception/public/events"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

type receptionWiring struct {
	rawStore    *storepostgres.Store
	codec       *receptionpersistence.EventCodec
	patientRepo *receptionpersistence.PatientRepository
	queueRepo   *receptionpersistence.ClinicQueueRepository
	kioskRepo   *receptionpersistence.KioskRepository
	daemon      *consumer.Daemon
}

func wireReception(
	ctx context.Context,
	opts Options,
	pool *pgxpool.Pool,
	enc *Encryption,
	cmdBus *command.Bus,
	queryBus *query.Bus,
	broker *gochannel.GoChannel,
) (*receptionWiring, error) {
	_ = ctx
	rawStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("reception.events"),
		storepostgres.WithStreamHeadsTable("reception.stream_heads"),
	))
	eventStore := wrapEventStore(opts, "reception", rawStore)
	snapshotStore := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("reception.snapshots"),
	))
	blind := receptionpersistence.NewBlindIndexer(opts.Config.HMACSecret)
	codec, err := receptionpersistence.NewEventCodec(receptionpersistence.CodecDeps{
		Keys: enc.Keys,
		Env:  enc.Env,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: reception event codec: %w", err)
	}

	patientDirectory := receptionprojections.NewPatientDirectoryProjection(enc.Keys, enc.Env, blind, snapshotStore)
	queueBoard := receptionprojections.NewQueueBoardProjection()
	kioskSessions := receptionprojections.NewKioskSessionsProjection(enc.Keys, enc.Env)
	patientDirectoryWrapped := wrapInlineProjection(opts, "reception", patientDirectory)
	queueBoardWrapped := wrapInlineProjection(opts, "reception", queueBoard)
	kioskSessionsWrapped := wrapInlineProjection(opts, "reception", kioskSessions)

	patientRepo, err := receptionpersistence.NewPatientRepository(
		pool, eventStore, snapshotStore, enc.Keys, enc.Env,
		[]cqrspostgres.Projection{patientDirectoryWrapped},
	)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: reception patient repository: %w", err)
	}
	queueRepo, err := receptionpersistence.NewClinicQueueRepository(
		pool, eventStore, snapshotStore, enc.Keys, enc.Env,
		[]cqrspostgres.Projection{queueBoardWrapped},
	)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: reception queue repository: %w", err)
	}
	kioskRepo, err := receptionpersistence.NewKioskRepository(
		pool, eventStore, snapshotStore, enc.Keys, enc.Env,
		[]cqrspostgres.Projection{kioskSessionsWrapped},
	)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: reception kiosk repository: %w", err)
	}

	invalidateKeyring := func() {
		if enc.Keyring != nil {
			enc.Keyring.Invalidate()
		}
	}
	if err := command.Register(cmdBus, receptioncqrs.NewRegisterPatientHandler(patientRepo, enc.Keys)); err != nil {
		return nil, err
	}
	if err := command.Register(cmdBus, receptioncqrs.NewCheckInPatientHandler(queueRepo)); err != nil {
		return nil, err
	}
	if err := command.Register(cmdBus, receptioncqrs.NewCallNextPatientHandler(queueRepo)); err != nil {
		return nil, err
	}
	if err := command.Register(cmdBus, receptioncqrs.NewErasePatientHandler(patientRepo, invalidateKeyring)); err != nil {
		return nil, err
	}
	if err := command.Register(cmdBus, receptioncqrs.NewIssueKioskTokenHandler(kioskRepo, enc.Keys)); err != nil {
		return nil, err
	}
	if err := command.Register(cmdBus, receptioncqrs.NewRevokeKioskTokenHandler(kioskRepo, invalidateKeyring)); err != nil {
		return nil, err
	}

	patientQueries := receptioncqrs.NewPatientQueries(pool, enc.Keys, enc.Env, blind)
	if err := query.Register(queryBus, query.Func[*receptionqueries.GetPatientByID, *receptionqueries.GetPatientByIDResponse](
		patientQueries.GetPatientByID,
	)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, query.Func[*receptionqueries.FindPatientByEmail, *receptionqueries.FindPatientByEmailResponse](
		patientQueries.FindPatientByEmail,
	)); err != nil {
		return nil, err
	}
	if err := query.Register(queryBus, query.Func[*receptionqueries.FindPatientByPhone, *receptionqueries.FindPatientByPhoneResponse](
		patientQueries.FindPatientByPhone,
	)); err != nil {
		return nil, err
	}
	queueQueries := receptioncqrs.NewQueueQueries(pool)
	if err := query.Register(queryBus, query.Func[*receptionqueries.GetClinicQueue, *receptionqueries.GetClinicQueueResponse](
		queueQueries.GetClinicQueue,
	)); err != nil {
		return nil, err
	}
	kioskQueries := receptioncqrs.NewKioskQueries(pool, enc.Keys, enc.Env)
	if err := query.Register(queryBus, query.Func[*receptionqueries.GetKioskSession, *receptionqueries.GetKioskSessionResponse](
		kioskQueries.GetKioskSession,
	)); err != nil {
		return nil, err
	}

	relayPublisher := receptionmessaging.NewBrokerPublisher(basePublisher(opts, broker))
	relay := receptionreactors.NewPatientCalledRelay(relayPublisher, receptionevents.PatientCalledV1Topic)
	var reactor consumer.Reactor = relay
	if opts.WrapReactor != nil {
		reactor = opts.WrapReactor("reception", reactor)
	}

	deadLetters := receptionmessaging.NewBrokerPublisher(broker)
	poison := relayPoisonHandler(deadLetters, receptionevents.PatientCalledV1Topic)
	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		reactor,
		consumer.OnEventTypes("PatientCalled"),
		consumer.WithMaxRetries(3),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return nil, fmt.Errorf("bootstrap: register PatientCalledRelay: %w", err)
	}
	daemon := consumer.New(
		pool,
		rawStore,
		registry,
		consumerDaemonOptions(opts.Config, "reception")...,
	)
	return &receptionWiring{
		rawStore:    rawStore,
		codec:       codec,
		patientRepo: patientRepo,
		queueRepo:   queueRepo,
		kioskRepo:   kioskRepo,
		daemon:      daemon,
	}, nil
}

func wrapEventStore(opts Options, bc string, inner store.EventStore) store.EventStore {
	if opts.WrapEventStore != nil {
		return opts.WrapEventStore(bc, inner)
	}
	return inner
}

func wrapInlineProjection(
	opts Options,
	bc string,
	inner cqrspostgres.Projection,
) cqrspostgres.Projection {
	if opts.WrapInlineProjection != nil {
		return opts.WrapInlineProjection(bc, inner)
	}
	return inner
}

func basePublisher(opts Options, inner message.Publisher) message.Publisher {
	if opts.WrapWatermillPublisher != nil {
		return opts.WrapWatermillPublisher(inner)
	}
	return inner
}
