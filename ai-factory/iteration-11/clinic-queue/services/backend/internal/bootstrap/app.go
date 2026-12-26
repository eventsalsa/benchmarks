package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	consultcqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	consultmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	consultpers "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	consultproj "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/projections"
	receptioncqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	receptionmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	receptionpers "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	receptionproj "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/projections"
	"github.com/example/clinic-queue/services/backend/migrations"
)

// App holds wired CQRS buses, database pool, and background messaging runners.
type App struct {
	Pool           *pgxpool.Pool
	Logger         *slog.Logger
	ReceptionCmd   *command.Bus
	ReceptionQuery *query.Bus
	ConsultCmd     *command.Bus
	ConsultQuery   *query.Bus
	CachingKeyring *kek.CachingKeyring
	RunMessaging   func(ctx context.Context) error
}

// Options allows integration tests to attach optional inner command middlewares (such as choreo trace).
type Options struct {
	ReceptionInnerCommandMW     []command.Middleware
	ConsultationsInnerCommandMW []command.Middleware
	SkipMigrations              bool
}

// Build wires the entire clinic-queue backend composition root without business logic or HTTP routes.
func Build(ctx context.Context, cfg Config, logger *slog.Logger, opts Options) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	poolCfg.MaxConns = 16
	poolCfg.MinConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	if !opts.SkipMigrations {
		if err := RunMigrations(pool); err != nil {
			pool.Close()
			return nil, fmt.Errorf("run migrations: %w", err)
		}
	}

	keyring, err := local.NewKeyringFromMap(map[string][]byte{cfg.KEKID: cfg.KEKKey}, cfg.KEKID)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init local keyring: %w", err)
	}
	cachingKeyring, err := kek.NewCachingKeyring(keyring, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init caching keyring: %w", err)
	}
	env := envelope.New(cachingKeyring, aesgcm.New())
	keyStore := encpostgres.NewStore(env, encpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	})
	hasher, err := hash.NewHMACHasher(cfg.HMACSecret)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init hmac hasher: %w", err)
	}

	// Reception stores & codecs.
	rStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "reception.events",
		StreamHeadsTable: "reception.stream_heads",
	})
	rSnap, err := snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: "reception.snapshots",
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init reception snapshot store: %w", err)
	}
	rCrypto := receptionpers.NewCrypto(keyStore, env, hasher)
	rCodec, err := receptionpers.NewEventCodec(rCrypto)
	if err != nil {
		pool.Close()
		return nil, err
	}

	// Consultations stores & codecs.
	cStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "consultations.events",
		StreamHeadsTable: "consultations.stream_heads",
	})
	cSnap, err := snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: "consultations.snapshots",
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init consultations snapshot store: %w", err)
	}
	cCrypto := consultpers.NewCrypto(keyStore, env)
	cCodec, err := consultpers.NewEventCodec(cCrypto)
	if err != nil {
		pool.Close()
		return nil, err
	}

	// Build command & query buses with canonical middleware ordering.
	rCmdBus, err := newCommandBus(receptioncqrs.ClassifyError, opts.ReceptionInnerCommandMW...)
	if err != nil {
		pool.Close()
		return nil, err
	}
	cCmdBus, err := newCommandBus(consultcqrs.ClassifyError, opts.ConsultationsInnerCommandMW...)
	if err != nil {
		pool.Close()
		return nil, err
	}
	rQBus, err := newQueryBus()
	if err != nil {
		pool.Close()
		return nil, err
	}
	cQBus, err := newQueryBus()
	if err != nil {
		pool.Close()
		return nil, err
	}

	if err := receptioncqrs.RegisterCommandHandlers(rCmdBus, receptioncqrs.CommandDeps{
		Pool:            pool,
		Store:           rStore,
		SnapshotStore:   rSnap,
		Codec:           rCodec,
		Crypto:          rCrypto,
		CachingKeyring:  cachingKeyring,
		PatientsProj:    receptionproj.NewPatientsProjection(rCodec, rCrypto),
		QueueProj:       receptionproj.NewQueueEntriesProjection(rCodec, rCrypto),
		CredentialsProj: receptionproj.NewKioskCredentialsProjection(rCodec),
		Outbox:          receptionmsg.OutboxWriter{},
	}); err != nil {
		pool.Close()
		return nil, err
	}
	if err := receptioncqrs.RegisterQueryHandlers(rQBus, receptioncqrs.QueryDeps{
		Pool:   pool,
		Crypto: rCrypto,
	}); err != nil {
		pool.Close()
		return nil, err
	}

	if err := consultcqrs.RegisterCommandHandlers(cCmdBus, consultcqrs.CommandDeps{
		Pool:          pool,
		Store:         cStore,
		SnapshotStore: cSnap,
		Codec:         cCodec,
		Crypto:        cCrypto,
		SummaryProj:   consultproj.NewConsultationsSummaryProjection(cCodec, cCrypto),
		IndexProj:     consultproj.NewPatientConsultationIndexProjection(cCodec),
		Outbox:        consultmsg.OutboxWriter{},
	}); err != nil {
		pool.Close()
		return nil, err
	}
	if err := consultcqrs.RegisterQueryHandlers(cQBus, consultcqrs.QueryDeps{
		Pool:   pool,
		Crypto: cCrypto,
	}); err != nil {
		pool.Close()
		return nil, err
	}

	runMessaging := buildMessagingRunner(cfg, pool, rCmdBus, cCmdBus, logger)

	return &App{
		Pool:           pool,
		Logger:         logger,
		ReceptionCmd:   rCmdBus,
		ReceptionQuery: rQBus,
		ConsultCmd:     cCmdBus,
		ConsultQuery:   cQBus,
		CachingKeyring: cachingKeyring,
		RunMessaging:   runMessaging,
	}, nil
}

// Close releases pool resources cleanly.
func (a *App) Close() {
	if a.Pool != nil {
		a.Pool.Close()
	}
}

// RunMigrations applies embedded goose SQL migrations against the PostgreSQL pool.
func RunMigrations(pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(db, ".")
}

func newCommandBus(classify func(error) error, inner ...command.Middleware) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	clsMW, err := command.ErrorClassifierMiddleware(classify)
	if err != nil {
		return nil, err
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		RetryIf: func(err error) bool {
			return err != nil && !command.IsRejected(err)
		},
	})
	if err != nil {
		return nil, err
	}

	mws := []command.Middleware{obsMW, command.DisallowNestedCommandMiddleware()}
	mws = append(mws, inner...)
	mws = append(mws, clsMW, retryMW)
	return command.NewBus(command.WithMiddleware(mws...))
}

func newQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
