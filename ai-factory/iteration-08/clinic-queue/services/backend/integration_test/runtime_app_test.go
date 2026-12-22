//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	consultationevents "clinic-queue/backend/internal/component/consultation/domain/events/v1"
	consultationpersistence "clinic-queue/backend/internal/component/consultation/infra/persistence"
	receptionevents "clinic-queue/backend/internal/component/reception/domain/events/v1"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
)

const (
	tokenReceptionist = "it-receptionist-token"
	tokenClinician    = "it-clinician-token"
	tokenAdmin        = "it-admin-token"

	testDataKEKID    = "clinic-data-kek-2026"
	testTransitKEKID = "reception-transit-kek-2026"

	testPoisonTopic = "eventsalsa.poison"
)

type testRuntime struct {
	t      *testing.T
	rec    *choreo.Recorder
	pool   *pgxpool.Pool
	crypto *testCrypto

	receptionEventStore       *storepostgres.Store
	consultationEventStore    *storepostgres.Store
	receptionSnapshotStore    *snapshotpostgres.Store
	consultationSnapshotStore *snapshotpostgres.Store

	receptionEventCodec    *receptionpersistence.EventCodec
	consultationEventCodec *consultationpersistence.EventCodec

	commandBus *command.Bus
	queryBus   *query.Bus
	handler    http.Handler
	publisher  *capturePublisher
	pubSub     *gochannel.GoChannel
	router     *message.Router
	daemon     *consumer.Daemon

	cancel     context.CancelFunc
	routerDone chan error
	daemonDone chan error
}

func newTestRuntime(t *testing.T) *testRuntime {
	t.Helper()
	resetTestDatabase(t)

	crypto, err := newTestCrypto()
	if err != nil {
		t.Fatalf("new crypto: %v", err)
	}
	rec := choreo.NewRecorder()

	receptionEventStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("reception.events"),
		storepostgres.WithStreamHeadsTable("reception.stream_heads"),
	))
	consultationEventStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("consultation.events"),
		storepostgres.WithStreamHeadsTable("consultation.stream_heads"),
	))
	receptionSnapshotStore := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("reception.snapshots"),
	))
	consultationSnapshotStore := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("consultation.snapshots"),
	))

	tracedReceptionStore := trace.WrapEventStore(rec, "reception", receptionEventStore)
	tracedConsultationStore := trace.WrapEventStore(rec, "consultation", consultationEventStore)

	receptionCodec, err := receptionpersistence.NewEventCodec(crypto.receptionKeys)
	if err != nil {
		crypto.Close()
		t.Fatalf("new reception event codec: %v", err)
	}
	consultationCodec, err := consultationpersistence.NewEventCodec(crypto.consultationKeys)
	if err != nil {
		crypto.Close()
		t.Fatalf("new consultation event codec: %v", err)
	}

	patientDirectory := trace.WrapInlineProjection(
		rec,
		"reception",
		"patient_directory",
		receptionpersistence.NewPatientProjection(crypto.receptionKeys, crypto.hasher),
	)
	queueDirectory := trace.WrapInlineProjection(
		rec,
		"reception",
		"queue_directory",
		receptionpersistence.NewQueueEntryProjection(crypto.receptionKeys),
	)
	queueDirectoryErase := receptionpersistence.NewQueueEraseProjection(queueDirectory)
	consultationDirectory := trace.WrapInlineProjection(
		rec,
		"consultation",
		"consultation_directory",
		consultationpersistence.NewConsultationProjection(crypto.consultationKeys),
	)
	followUpDirectory := trace.WrapInlineProjection(
		rec,
		"consultation",
		"follow_up_directory",
		consultationpersistence.NewFollowUpProjection(crypto.consultationKeys),
	)
	followUpErase := consultationpersistence.NewFollowUpEraseProjection(followUpDirectory)

	patientRepo, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[receptionevents.Event]{
		DB:          testPool,
		EventStore:  tracedReceptionStore,
		Reader:      tracedReceptionStore,
		Codec:       receptionCodec,
		StreamType:  "patient",
		Projections: []eventsalsaenc.Projection{patientDirectory, queueDirectoryErase},
	})
	if err != nil {
		crypto.Close()
		t.Fatalf("new patient repository: %v", err)
	}
	queueEntryRepo, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[receptionevents.Event]{
		DB:          testPool,
		EventStore:  tracedReceptionStore,
		Reader:      tracedReceptionStore,
		Codec:       receptionCodec,
		StreamType:  "queue_entry",
		Projections: []eventsalsaenc.Projection{queueDirectory},
	})
	if err != nil {
		crypto.Close()
		t.Fatalf("new queue entry repository: %v", err)
	}
	kioskTokenRepo, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[receptionevents.Event]{
		DB:         testPool,
		EventStore: tracedReceptionStore,
		Reader:     tracedReceptionStore,
		Codec:      receptionCodec,
		StreamType: "kiosk_token",
	})
	if err != nil {
		crypto.Close()
		t.Fatalf("new kiosk token repository: %v", err)
	}
	consultationRepo, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[consultationevents.Event]{
		DB:          testPool,
		EventStore:  tracedConsultationStore,
		Reader:      tracedConsultationStore,
		Codec:       consultationCodec,
		StreamType:  "consultation",
		Projections: []eventsalsaenc.Projection{consultationDirectory, followUpErase},
	})
	if err != nil {
		crypto.Close()
		t.Fatalf("new consultation repository: %v", err)
	}
	followUpRepo, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[consultationevents.Event]{
		DB:          testPool,
		EventStore:  tracedConsultationStore,
		Reader:      tracedConsultationStore,
		Codec:       consultationCodec,
		StreamType:  "follow_up",
		Projections: []eventsalsaenc.Projection{followUpDirectory},
	})
	if err != nil {
		crypto.Close()
		t.Fatalf("new follow-up repository: %v", err)
	}

	receptionSnapshots, err := receptionpersistence.NewSnapshotRepositories(
		tracedReceptionStore,
		receptionSnapshotStore,
		crypto.receptionKeys,
	)
	if err != nil {
		crypto.Close()
		t.Fatalf("new reception snapshot repositories: %v", err)
	}
	consultationSnapshots, err := consultationpersistence.NewSnapshotRepository(
		tracedConsultationStore,
		consultationSnapshotStore,
		crypto.consultationKeys,
	)
	if err != nil {
		crypto.Close()
		t.Fatalf("new consultation snapshot repository: %v", err)
	}
	followUpSnapshots, err := consultationpersistence.NewFollowUpSnapshotRepository(
		tracedConsultationStore,
		consultationSnapshotStore,
		crypto.consultationKeys,
	)
	if err != nil {
		crypto.Close()
		t.Fatalf("new follow-up snapshot repository: %v", err)
	}

	commandBus, err := command.NewBus(
		command.WithErrorClassifier(classifyTestCommandError),
		command.WithMiddleware(
			command.ObservabilityMiddleware(),
			command.DisallowNestedCommandMiddleware(),
			trace.RoutedCommandMiddleware(rec, resolveCommandBC, trace.WithActorExtractor(actorFromContext)),
			command.RetryMiddleware(command.RetryConfig{
				MaxAttempts: 3,
				RetryIf:     eventsalsaenc.IsConcurrencyConflict,
			}),
		),
	)
	if err != nil {
		crypto.Close()
		t.Fatalf("new command bus: %v", err)
	}
	queryBus, err := query.NewBus(
		query.WithMiddleware(
			query.ObservabilityMiddleware(),
			query.DisallowInCommandMiddleware(),
		),
	)
	if err != nil {
		crypto.Close()
		t.Fatalf("new query bus: %v", err)
	}

	registerReceptionHandlers(commandBus, queryBus, crypto, patientRepo, queueEntryRepo, kioskTokenRepo, receptionSnapshots, receptionSnapshotStore)
	registerConsultationHandlers(commandBus, queryBus, crypto, consultationRepo, followUpRepo, consultationSnapshots, followUpSnapshots, consultationSnapshotStore)

	messaging, err := newTestMessaging(t, crypto, rec, receptionEventStore, commandBus)
	if err != nil {
		crypto.Close()
		t.Fatalf("new messaging runtime: %v", err)
	}

	deliveryHandler, err := newTestHTTPHandler(commandBus, queryBus)
	if err != nil {
		_ = messaging.router.Close()
		messaging.daemon.Stop()
		crypto.Close()
		t.Fatalf("new HTTP handler: %v", err)
	}

	rt := &testRuntime{
		t:                         t,
		rec:                       rec,
		pool:                      testPool,
		crypto:                    crypto,
		receptionEventStore:       receptionEventStore,
		consultationEventStore:    consultationEventStore,
		receptionSnapshotStore:    receptionSnapshotStore,
		consultationSnapshotStore: consultationSnapshotStore,
		receptionEventCodec:       receptionCodec,
		consultationEventCodec:    consultationCodec,
		commandBus:                commandBus,
		queryBus:                  queryBus,
		handler:                   withActorContextMiddleware(deliveryHandler),
		publisher:                 messaging.publisher,
		pubSub:                    messaging.pubSub,
		router:                    messaging.router,
		daemon:                    messaging.daemon,
		cancel:                    messaging.cancel,
		routerDone:                messaging.routerDone,
		daemonDone:                messaging.daemonDone,
	}
	t.Cleanup(rt.close)
	return rt
}

func (r *testRuntime) close() {
	r.cancel()
	_ = r.router.Close()
	r.daemon.Stop()
	select {
	case <-r.routerDone:
	case <-time.After(5 * time.Second):
	}
	select {
	case <-r.daemonDone:
	case <-time.After(5 * time.Second):
	}
	if r.pubSub != nil {
		_ = r.pubSub.Close()
	}
	r.crypto.Close()
}

func (r *testRuntime) queryInt(query string, args ...any) int {
	r.t.Helper()
	var count int
	if err := r.pool.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		r.t.Fatalf("query %q: %v", query, err)
	}
	return count
}

func (r *testRuntime) queryString(query string, args ...any) string {
	r.t.Helper()
	var value string
	if err := r.pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		r.t.Fatalf("query %q: %v", query, err)
	}
	return value
}

func (r *testRuntime) waitFor(description string, condition func() (bool, error)) {
	r.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ok, err := condition()
		if err != nil {
			r.t.Fatalf("wait for %s: %v", description, err)
		}
		if ok {
			return
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(15 * time.Millisecond)
	}
}
