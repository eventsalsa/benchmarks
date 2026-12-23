package bootstrap

import (
	"context"
	"net/http"
	"sync"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

type App struct {
	cfg            Config
	pool           *pgxpool.Pool
	crypto         *cryptoStack
	cryptoCleanup  func()
	buses          *busSet
	receptionStore *recpersistence.Bundle
	consultStore   *conspersistence.Bundle
	messaging      *messagingRuntime
	httpHandler    http.Handler

	workerMu     sync.Mutex
	workerCancel context.CancelFunc
	routerCancel context.CancelFunc
	workerWG     sync.WaitGroup
	workerErr    chan error
	stopOnce     sync.Once
}

func New(ctx context.Context, cfg Config) (*App, error) {
	pool, err := openDatabase(ctx, cfg)
	if err != nil {
		return nil, err
	}
	crypto, cryptoCleanup, err := newCryptoStack(cfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	cleanup := func() {
		cryptoCleanup()
		pool.Close()
	}
	receptionStore, consultStore, err := newPersistenceBundles(cfg, pool, crypto)
	if err != nil {
		cleanup()
		return nil, err
	}
	buses, err := newBuses(cfg)
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := registerBusHandlers(buses, receptionStore, consultStore, crypto); err != nil {
		cleanup()
		return nil, err
	}
	messaging, err := newMessagingRuntime(cfg, pool, receptionStore, buses.consultationCommands, crypto)
	if err != nil {
		cleanup()
		return nil, err
	}
	httpHandler, err := newHTTPHandler(cfg, buses)
	if err != nil {
		cleanup()
		return nil, err
	}
	return &App{
		cfg:            cfg,
		pool:           pool,
		crypto:         crypto,
		cryptoCleanup:  cryptoCleanup,
		buses:          buses,
		receptionStore: receptionStore,
		consultStore:   consultStore,
		messaging:      messaging,
		httpHandler:    httpHandler,
		workerErr:      make(chan error, 2),
	}, nil
}

func (a *App) HTTPHandler() http.Handler {
	return a.httpHandler
}

func (a *App) RawPublisher() message.Publisher {
	return a.messaging.rawPublisher
}
