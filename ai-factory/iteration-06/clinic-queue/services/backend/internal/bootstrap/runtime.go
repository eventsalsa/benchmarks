package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	consultationmessaging "clinicqueue/internal/component/consultation/infra/messaging"
	consultationpersistence "clinicqueue/internal/component/consultation/infra/persistence"
	receptionpersistence "clinicqueue/internal/component/reception/infra/persistence"
	receptionreactors "clinicqueue/internal/component/reception/infra/reactors"
	receptionevents "clinicqueue/internal/component/reception/public/events"
)

// Options configures Runtime construction and exposes test-only tracing hooks.
type Options struct {
	Config                 Config
	CommandMiddlewares     []command.Middleware
	WrapEventStore         func(bc string, inner store.EventStore) store.EventStore
	WrapInlineProjection   func(bc string, inner cqrspostgres.Projection) cqrspostgres.Projection
	WrapReactor            func(bc string, inner consumer.Reactor) consumer.Reactor
	WrapWatermillPublisher func(inner message.Publisher) message.Publisher
	WrapSubscriberHandler  func(bc, name string, inner func(*message.Message) error) func(*message.Message) error
}

// Runtime owns the wired buses, pool, broker, consumers, and Watermill router.
type Runtime struct {
	cfg      Config
	pool     *pgxpool.Pool
	enc      *Encryption
	cmdBus   *command.Bus
	queryBus *query.Bus
	broker   *gochannel.GoChannel
	router   *message.Router
	daemons  []*consumer.Daemon

	rawReceptionStore    *storepostgres.Store
	rawConsultationStore *storepostgres.Store
	receptionCodec       *receptionpersistence.EventCodec
	consultationCodec    *consultationpersistence.EventCodec
	patientRepo          *receptionpersistence.PatientRepository
	queueRepo            *receptionpersistence.ClinicQueueRepository
	kioskRepo            *receptionpersistence.KioskRepository
	consultationRepo     *consultationpersistence.ConsultationRepository

	mu        sync.Mutex
	runCtx    context.Context
	runCancel context.CancelFunc
	wg        sync.WaitGroup
	closeOnce sync.Once
	closed    bool
}

// NewRuntime wires the monolith dependencies and returns an unstarted Runtime.
func NewRuntime(ctx context.Context, opts Options) (*Runtime, error) {
	opts.Config = opts.Config.withDefaults()
	pool, err := NewPool(ctx, opts.Config)
	if err != nil {
		return nil, err
	}
	enc, err := NewEncryption(opts.Config)
	if err != nil {
		pool.Close()
		return nil, err
	}
	cmdBus, err := newCommandBus(opts.CommandMiddlewares)
	if err != nil {
		pool.Close()
		return nil, err
	}
	queryBus, err := newQueryBus()
	if err != nil {
		pool.Close()
		return nil, err
	}
	broker := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: 1024,
		Persistent:          true,
	}, watermill.NopLogger{})

	reception, err := wireReception(ctx, opts, pool, enc, cmdBus, queryBus, broker)
	if err != nil {
		_ = broker.Close()
		pool.Close()
		return nil, err
	}
	consultation, err := wireConsultation(opts, pool, enc, cmdBus, queryBus, broker)
	if err != nil {
		_ = broker.Close()
		pool.Close()
		return nil, err
	}

	return &Runtime{
		cfg:                  opts.Config,
		pool:                 pool,
		enc:                  enc,
		cmdBus:               cmdBus,
		queryBus:             queryBus,
		broker:               broker,
		router:               consultation.router,
		daemons:              []*consumer.Daemon{reception.daemon, consultation.daemon},
		rawReceptionStore:    reception.rawStore,
		rawConsultationStore: consultation.rawStore,
		receptionCodec:       reception.codec,
		consultationCodec:    consultation.codec,
		patientRepo:          reception.patientRepo,
		queueRepo:            reception.queueRepo,
		kioskRepo:            reception.kioskRepo,
		consultationRepo:     consultation.repo,
	}, nil
}

// Start launches both consumer daemons and the Watermill router, then waits
// until every consumer is ready and the router is running.
func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return errors.New("bootstrap: runtime already closed")
	}
	if r.runCancel != nil {
		r.mu.Unlock()
		return errors.New("bootstrap: runtime already started")
	}
	runCtx, cancel := context.WithCancel(context.Background())
	r.runCtx = runCtx
	r.runCancel = cancel
	r.mu.Unlock()

	errCh := make(chan error, len(r.daemons)+1)
	for _, d := range r.daemons {
		daemon := d
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			if err := daemon.Start(runCtx); err != nil && runCtx.Err() == nil {
				select {
				case errCh <- err:
				default:
				}
			}
		}()
	}
	for _, d := range r.daemons {
		if err := d.WaitReady(ctx); err != nil {
			r.Close()
			return fmt.Errorf("bootstrap: consumer wait ready: %w", err)
		}
	}
	if r.router != nil {
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			if err := r.router.Run(runCtx); err != nil && runCtx.Err() == nil {
				select {
				case errCh <- err:
				default:
				}
			}
		}()
		select {
		case <-r.router.Running():
		case err := <-errCh:
			r.Close()
			return err
		case <-ctx.Done():
			r.Close()
			return ctx.Err()
		}
	}
	return nil
}

// Close stops daemons, closes the router, broker, and database pool.
func (r *Runtime) Close() {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closed = true
		cancel := r.runCancel
		r.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		if r.router != nil {
			_ = r.router.Close()
		}
		for _, d := range r.daemons {
			d.Stop()
		}
		r.wg.Wait()
		if r.broker != nil {
			_ = r.broker.Close()
		}
		if r.pool != nil {
			r.pool.Close()
		}
	})
}

// CommandBus returns the shared command bus.
func (r *Runtime) CommandBus() *command.Bus { return r.cmdBus }

// QueryBus returns the shared query bus.
func (r *Runtime) QueryBus() *query.Bus { return r.queryBus }

// Pool returns the shared database pool.
func (r *Runtime) Pool() *pgxpool.Pool { return r.pool }

// Broker returns the in-process Watermill GoChannel broker.
func (r *Runtime) Broker() *gochannel.GoChannel { return r.broker }

// Encryption returns the wired encryption stack.
func (r *Runtime) Encryption() *Encryption { return r.enc }

// PatientRepository returns the reception patient repository for snapshot tests.
func (r *Runtime) PatientRepository() *receptionpersistence.PatientRepository { return r.patientRepo }

// ConsultationRepository returns the consultation repository for snapshot tests.
func (r *Runtime) ConsultationRepository() *consultationpersistence.ConsultationRepository {
	return r.consultationRepo
}

// RawReceptionStore returns the raw reception event store.
func (r *Runtime) RawReceptionStore() *storepostgres.Store { return r.rawReceptionStore }

// ReceptionStore returns the raw reception event store for replay tests.
func (r *Runtime) ReceptionStore() *storepostgres.Store { return r.rawReceptionStore }

// RawConsultationStore returns the raw consultation event store.
func (r *Runtime) RawConsultationStore() *storepostgres.Store { return r.rawConsultationStore }

// ConsultationStore returns the raw consultation event store for replay tests.
func (r *Runtime) ConsultationStore() *storepostgres.Store { return r.rawConsultationStore }

// KeyStore returns the shared PostgreSQL encryption keystore.
func (r *Runtime) KeyStore() *encryptionpostgres.Store { return r.enc.Keys }

// ReceptionCodec returns the reception event codec for replay tests.
func (r *Runtime) ReceptionCodec() *receptionpersistence.EventCodec { return r.receptionCodec }

// ConsultationCodec returns the consultation event codec for replay tests.
func (r *Runtime) ConsultationCodec() *consultationpersistence.EventCodec { return r.consultationCodec }

// QueueRepository returns the reception clinic queue repository for tests.
func (r *Runtime) QueueRepository() *receptionpersistence.ClinicQueueRepository { return r.queueRepo }

// KioskRepository returns the reception kiosk repository for tests.
func (r *Runtime) KioskRepository() *receptionpersistence.KioskRepository { return r.kioskRepo }

func relayPoisonHandler(pub receptionreactors.Publisher, topic string) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		for i := range events {
			pe := events[i]
			metadata := map[string]string{
				receptionevents.MetadataEventID: pe.EventID.String(),
				"event_type":                    pe.EventType,
				"handler":                       handlerName,
			}
			if pe.TraceID.Valid && pe.TraceID.String != "" {
				metadata[receptionevents.MetadataTraceID] = pe.TraceID.String
			}
			if cause != nil {
				metadata["error"] = cause.Error()
			}
			if err := pub.Publish(ctx, topic+consultationmessaging.DLQTopicSuffix, pe.Payload, metadata); err != nil {
				return err
			}
		}
		return nil
	}
}

func consumerDaemonOptions(cfg Config, schema string) []consumer.Option {
	return []consumer.Option{
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(schema + ".consumer_instances"),
		consumer.WithAssignmentsTable(schema + ".consumer_assignments"),
		consumer.WithCheckpointsTable(schema + ".consumer_checkpoints"),
		consumer.WithLeaderLeasesTable(schema + ".consumer_leader_leases"),
		consumer.WithPollInterval(cfg.PollInterval),
		consumer.WithDispatcherInterval(cfg.DispatcherInterval),
		consumer.WithRebalanceInterval(cfg.RebalanceInterval),
		consumer.WithHeartbeatInterval(cfg.HeartbeatInterval),
		consumer.WithBatchPause(cfg.BatchPause),
	}
}
