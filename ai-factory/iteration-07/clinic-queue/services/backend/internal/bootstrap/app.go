package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	consultationcqrs "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/cqrs"
	receptioncqrs "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

// App owns the wired buses, HTTP handler, and background messaging runtime.
type App struct {
	Handler    http.Handler
	CommandBus *command.Bus
	QueryBus   *query.Bus
	cancel     context.CancelFunc
	runtime    *messagingRuntime
	stopOnce   sync.Once
}

// New wires the application and starts the outbound relay daemon and inbound ACL router.
func New(ctx context.Context, pool *pgxpool.Pool, cfg Config, opts ...Option) (*App, error) {
	var options Options
	for _, opt := range opts {
		opt(&options)
	}
	kekID := cfg.KEKID
	if kekID == "" {
		kekID = defaultKEKID
	}
	rawKeyring, err := local.NewKeyringFromMap(map[string][]byte{kekID: cfg.KEKKey}, kekID)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: build local keyring: %w", err)
	}
	cachingKeyring, err := kek.NewCachingKeyring(rawKeyring, kek.CacheConfig{
		TTL:        30 * time.Second,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: build caching keyring: %w", err)
	}
	env := envelope.New(cachingKeyring, aesgcm.New())
	keyStore := encryptionpostgres.NewStore(env, encryptionpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	})
	hasher := hash.NewHMACHasher(cfg.PhoneBlindIndexSecret)

	commandBus, err := newCommandBus(options)
	if err != nil {
		return nil, err
	}
	queryBus, err := newQueryBus()
	if err != nil {
		return nil, err
	}

	reception, err := buildReceptionModule(pool, keyStore, env, cachingKeyring, hasher, options)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: wire reception module: %w", err)
	}
	consultation, err := buildConsultationModule(pool, keyStore, env, cachingKeyring, options)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: wire consultation module: %w", err)
	}
	if err := receptioncqrs.RegisterCommandHandlers(commandBus, reception.commandHandlers); err != nil {
		return nil, err
	}
	if err := receptioncqrs.RegisterQueryHandlers(queryBus, reception.queryHandlers); err != nil {
		return nil, err
	}
	if err := consultationcqrs.RegisterCommandHandlers(commandBus, consultation.commandHandlers); err != nil {
		return nil, err
	}
	if err := consultationcqrs.RegisterQueryHandlers(queryBus, consultation.queryHandlers); err != nil {
		return nil, err
	}

	runtime, err := buildMessagingRuntime(pool, reception.rawEventStore, commandBus, options)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: wire messaging runtime: %w", err)
	}
	httpServer := rest.NewServer(rest.Deps{
		CommandBus:  commandBus,
		QueryBus:    queryBus,
		Kiosk:       reception.kiosk,
		BillingKeys: consultation.billingKeyRotator,
		AuthSecret:  cfg.AuthHMACSecret,
	})

	appCtx, cancel := context.WithCancel(context.Background())
	if err := startMessaging(appCtx, runtime); err != nil {
		cancel()
		runtime.daemon.Stop()
		_ = runtime.router.Close()
		_ = runtime.broker.Close()
		return nil, fmt.Errorf("bootstrap: start messaging runtime: %w", err)
	}

	return &App{
		Handler:    httpServer.Routes(),
		CommandBus: commandBus,
		QueryBus:   queryBus,
		cancel:     cancel,
		runtime:    runtime,
	}, nil
}

// Stop cancels background loops and closes the broker and router.
func (a *App) Stop() {
	if a == nil {
		return
	}
	a.stopOnce.Do(func() {
		if a.cancel != nil {
			a.cancel()
		}
		if a.runtime != nil {
			if a.runtime.daemon != nil {
				a.runtime.daemon.Stop()
			}
			if a.runtime.router != nil {
				_ = a.runtime.router.Close()
			}
			if a.runtime.broker != nil {
				_ = a.runtime.broker.Close()
			}
		}
	})
}
