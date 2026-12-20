package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	consultationcqrs "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/cqrs"
	consultationmessaging "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/messaging"
	consultationpersistence "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	consultationprojections "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/projections"
	consultationsubscribers "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/subscribers"
	triagecqrs "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/cqrs"
	triagepersistence "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/persistence"
	triageprojections "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/projections"
	triagereactors "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/reactors"
	triageevents "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/events"
)

const (
	defaultKEKID           = "clinic-kek-v1"
	kekCacheTTL            = 5 * time.Minute
	kekCacheMaxEntries     = 1024
	encryptionKeysSchema   = "public"
	encryptionKeysTable    = "encryption_keys"
	triageQueueReadModel   = "triage_queue"
	consultationsReadModel = "consultations"
	patientTriagedHandler  = "patient_triaged"
	shutdownWaitTimeout    = 10 * time.Second
)

type Config struct {
	DatabaseURL string
	LocalKEK    []byte
	KEKID       string
	KEKWrapper  kek.Wrapper
}

// Options carries optional test-only wrappers without importing test tracing
// frameworks into production packages.
type Options struct {
	StoreWrapper            func(boundedContext string, raw store.EventStore) store.EventStore
	InlineProjectionWrapper func(boundedContext, readModel string, projection cqrspostgres.Projection) cqrspostgres.Projection
	ReactorWrapper          func(boundedContext string, reactor consumer.Reactor) consumer.Reactor
	ExtraCommandMiddleware  []command.Middleware
	PublisherWrapper        func(raw message.Publisher) message.Publisher
	SubscriberWrapper       func(raw message.Subscriber) message.Subscriber
}

type Option func(*Options)

func WithOptions(opts Options) Option {
	return func(dst *Options) {
		*dst = opts
	}
}

func WithStoreWrapper(fn func(boundedContext string, raw store.EventStore) store.EventStore) Option {
	return func(dst *Options) { dst.StoreWrapper = fn }
}

func WithInlineProjectionWrapper(fn func(boundedContext, readModel string, projection cqrspostgres.Projection) cqrspostgres.Projection) Option {
	return func(dst *Options) { dst.InlineProjectionWrapper = fn }
}

func WithReactorWrapper(fn func(boundedContext string, reactor consumer.Reactor) consumer.Reactor) Option {
	return func(dst *Options) { dst.ReactorWrapper = fn }
}

func WithExtraCommandMiddleware(mws ...command.Middleware) Option {
	return func(dst *Options) { dst.ExtraCommandMiddleware = append(dst.ExtraCommandMiddleware, mws...) }
}

func WithPublisherWrapper(fn func(raw message.Publisher) message.Publisher) Option {
	return func(dst *Options) { dst.PublisherWrapper = fn }
}

func WithSubscriberWrapper(fn func(raw message.Subscriber) message.Subscriber) Option {
	return func(dst *Options) { dst.SubscriberWrapper = fn }
}

type App struct {
	Pool       *pgxpool.Pool
	CommandBus *command.Bus
	QueryBus   *query.Bus
	RawStore   *storepostgres.Store
	Router     *message.Router
	Daemon     *consumer.Daemon
	Poison     *PoisonRecorder

	BrokerPublisher  message.Publisher
	BrokerSubscriber message.Subscriber

	cachingKeyring *kek.CachingKeyring
	broker         gochannelClose
	cancel         context.CancelFunc
	daemonErr      chan error
	routerErr      chan error
	closeOnce      sync.Once
}

// gochannelClose abstracts the broker Close method for cleanup.
type gochannelClose interface {
	Close() error
}

func New(ctx context.Context, cfg Config, opts ...Option) (*App, error) {
	var options Options
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	pool, err := newPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	var cachingKeyring *kek.CachingKeyring
	var runtime *messagingRuntime
	cleanup := func() {
		if runtime != nil && runtime.broker != nil {
			_ = runtime.broker.Close()
		}
		if cachingKeyring != nil {
			cachingKeyring.Close()
		}
		pool.Close()
	}

	kekID := cfg.KEKID
	if kekID == "" {
		kekID = defaultKEKID
	}
	var (
		wrapper     kek.Wrapper
		activeKEKID string
	)
	if cfg.KEKWrapper != nil {
		wrapper = cfg.KEKWrapper
		activeKEKID = wrapper.ID()
	} else {
		if len(cfg.LocalKEK) == 0 {
			cleanup()
			return nil, errors.New("bootstrap: either KEKWrapper or LocalKEK is required")
		}
		wrapper, err = local.NewWrapper(kekID, cfg.LocalKEK)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("bootstrap local KEK: %w", err)
		}
		activeKEKID = kekID
	}
	keyring, err := kek.NewKeyring(activeKEKID, wrapper)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("bootstrap keyring: %w", err)
	}
	cachingKeyring, err = kek.NewCachingKeyring(keyring, kek.CacheConfig{
		TTL:        kekCacheTTL,
		MaxEntries: kekCacheMaxEntries,
	})
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("bootstrap caching keyring: %w", err)
	}
	env := envelope.New(cachingKeyring, aesgcm.New())
	keyStore := encpostgres.NewStore(env, encpostgres.Config{
		Schema: encryptionKeysSchema,
		Table:  encryptionKeysTable,
	})

	rawStore := storepostgres.NewStore(storepostgres.DefaultStoreConfig())

	triageEventStore := store.EventStore(rawStore)
	consultationEventStore := store.EventStore(rawStore)
	if options.StoreWrapper != nil {
		triageEventStore = options.StoreWrapper("triage", rawStore)
		consultationEventStore = options.StoreWrapper("consultation", rawStore)
	}

	triageProjection := cqrspostgres.Projection(triageprojections.NewTriageQueueProjection(keyStore, triagepersistence.ContactPhoneScope))
	if options.InlineProjectionWrapper != nil {
		triageProjection = options.InlineProjectionWrapper("triage", triageQueueReadModel, triageProjection)
	}
	consultationProjection := cqrspostgres.Projection(consultationprojections.NewConsultationsProjection())
	if options.InlineProjectionWrapper != nil {
		consultationProjection = options.InlineProjectionWrapper("consultation", consultationsReadModel, consultationProjection)
	}

	triageCodec, err := triagepersistence.NewEventCodec(keyStore, env)
	if err != nil {
		cleanup()
		return nil, err
	}
	consultationCodec, err := cqrspostgres.NewEventMapCodec[any](
		consultationpersistence.MarshalEvent,
		consultationpersistence.FromESEventAs[any],
	)
	if err != nil {
		cleanup()
		return nil, err
	}

	triageRepo, err := triagepersistence.NewTriageRepository(
		pool,
		triageEventStore,
		triageCodec,
		[]cqrspostgres.Projection{triageProjection},
	)
	if err != nil {
		cleanup()
		return nil, err
	}
	consultationRepo, err := consultationpersistence.NewConsultationRepository(
		pool,
		consultationEventStore,
		consultationCodec,
		[]cqrspostgres.Projection{consultationProjection},
	)
	if err != nil {
		cleanup()
		return nil, err
	}

	commandBus, err := newCommandBus(options)
	if err != nil {
		cleanup()
		return nil, err
	}
	queryBus, err := newQueryBus()
	if err != nil {
		cleanup()
		return nil, err
	}

	if err := triagecqrs.RegisterCommandHandlers(commandBus, pool, triageRepo, keyStore, cachingKeyring); err != nil {
		cleanup()
		return nil, err
	}
	if err := consultationcqrs.RegisterCommandHandlers(commandBus, consultationRepo); err != nil {
		cleanup()
		return nil, err
	}
	if err := triagecqrs.RegisterQueryHandlers(queryBus, pool, triageRepo); err != nil {
		cleanup()
		return nil, err
	}
	if err := consultationcqrs.RegisterQueryHandlers(queryBus, pool); err != nil {
		cleanup()
		return nil, err
	}

	runtime = newMessaging(options)
	relay := triagereactors.NewPatientTriagedRelay(runtime.relayPublisher, triageevents.TopicPatientTriagedV1)
	var reactor consumer.Reactor = relay
	if options.ReactorWrapper != nil {
		reactor = options.ReactorWrapper("triage", reactor)
	}
	poison := &PoisonRecorder{}
	daemon, err := newDaemon(pool, rawStore, reactor, poison)
	if err != nil {
		cleanup()
		return nil, err
	}

	triagedHandler := consultationsubscribers.NewPatientTriagedHandler(commandBus)
	router, err := consultationmessaging.NewRouter(
		runtime.routerPublisher,
		runtime.routerSubscriber,
		patientTriagedHandler,
		triageevents.TopicPatientTriagedV1,
		triagedHandler.HandleMessage,
	)
	if err != nil {
		cleanup()
		return nil, err
	}

	return &App{
		Pool:             pool,
		CommandBus:       commandBus,
		QueryBus:         queryBus,
		RawStore:         rawStore,
		Router:           router,
		Daemon:           daemon,
		Poison:           poison,
		BrokerPublisher:  runtime.broker,
		BrokerSubscriber: runtime.broker,
		cachingKeyring:   cachingKeyring,
		broker:           runtime.broker,
	}, nil
}

func (a *App) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel

	a.routerErr = make(chan error, 1)
	a.daemonErr = make(chan error, 1)

	go func() {
		a.routerErr <- a.Router.Run(runCtx)
	}()

	select {
	case <-a.Router.Running():
	case err := <-a.routerErr:
		cancel()
		if err == nil {
			err = errors.New("bootstrap: router stopped before running")
		}
		return err
	case <-ctx.Done():
		cancel()
		return ctx.Err()
	}

	go func() {
		a.daemonErr <- a.Daemon.Start(runCtx)
	}()

	if err := a.Daemon.WaitReady(ctx); err != nil {
		cancel()
		a.Daemon.Stop()
		return err
	}
	return nil
}

func (a *App) WaitReady(ctx context.Context) error {
	return a.Daemon.WaitReady(ctx)
}

func (a *App) Close() error {
	var closeErr error
	a.closeOnce.Do(func() {
		if a.cancel != nil {
			a.cancel()
		}
		if a.Daemon != nil {
			a.Daemon.Stop()
		}
		if a.Router != nil {
			if err := a.Router.Close(); err != nil {
				closeErr = errors.Join(closeErr, err)
			}
		}
		if a.broker != nil {
			if err := a.broker.Close(); err != nil {
				closeErr = errors.Join(closeErr, err)
			}
		}

		waitCh := func(ch chan error, label string) {
			if ch == nil {
				return
			}
			timer := time.NewTimer(shutdownWaitTimeout)
			defer timer.Stop()
			select {
			case <-ch:
			case <-timer.C:
				closeErr = errors.Join(closeErr, fmt.Errorf("bootstrap: %s shutdown timed out", label))
			}
		}
		waitCh(a.routerErr, "router")
		waitCh(a.daemonErr, "daemon")

		if a.cachingKeyring != nil {
			a.cachingKeyring.Close()
		}
		if a.Pool != nil {
			a.Pool.Close()
		}
	})
	return closeErr
}
