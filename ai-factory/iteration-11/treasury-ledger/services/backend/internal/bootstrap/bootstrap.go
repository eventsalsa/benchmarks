package bootstrap

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	keklocal "eventsalsa.dev/encryption/kek/local"
	encpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snappg "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepg "eventsalsa.dev/store/postgres"

	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgermsg "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/messaging"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgersub "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgercmd "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerq "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transferspers "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersproj "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transfersreact "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transferspub "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transfercmd "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transferq "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
)

// Config holds process configuration loaded from environment variables.
type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	NATSURL           string
	APIBearerToken    string
	WebhookHMACSecret string
	KEKID             string
	KEKKeyBase64      string
	Logger            *slog.Logger
}

// LoadConfigFromEnv reads runtime configuration from environment variables.
func LoadConfigFromEnv(logger *slog.Logger) Config {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":18200"
	}
	return Config{
		HTTPAddr:          addr,
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		NATSURL:           os.Getenv("NATS_URL"),
		APIBearerToken:    os.Getenv("API_BEARER_TOKEN"),
		WebhookHMACSecret: os.Getenv("WEBHOOK_HMAC_SECRET"),
		KEKID:             os.Getenv("TREASURY_KEK_ID"),
		KEKKeyBase64:      os.Getenv("TREASURY_KEK_KEY"),
		Logger:            logger,
	}
}

// App holds wired CQRS buses, stores, and infrastructure handles.
type App struct {
	Pool           *pgxpool.Pool
	CommandBus     *command.Bus
	QueryBus       *query.Bus
	TransfersStore *storepg.Store
	LedgerStore    *storepg.Store
	TransfersCodec *transferspers.EventCodecAdapter
	Env            *envelope.Envelope
	KeyStore       *encpg.Store
	Logger         *slog.Logger
}

// NewApp wires PostgreSQL pools, envelope encryption, event stores, snapshots, and CQRS buses.
func NewApp(ctx context.Context, cfg Config) (*App, error) {
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if cfg.KEKID == "" || cfg.KEKKeyBase64 == "" {
		return nil, errors.New("TREASURY_KEK_ID and TREASURY_KEK_KEY are required")
	}
	rawKEK, err := base64.StdEncoding.DecodeString(cfg.KEKKeyBase64)
	if err != nil {
		return nil, fmt.Errorf("decode TREASURY_KEK_KEY: %w", err)
	}
	innerKR, err := keklocal.NewKeyringFromMap(map[string][]byte{cfg.KEKID: rawKEK}, cfg.KEKID)
	if err != nil {
		return nil, fmt.Errorf("init local keyring: %w", err)
	}
	cachingKR, err := kek.NewCachingKeyring(innerKR, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("init caching keyring: %w", err)
	}
	env := envelope.New(cachingKR, aesgcm.New())
	keyStore := encpg.NewStore(env, encpg.Config{
		Schema: encpg.DefaultSchema,
		Table:  encpg.DefaultTable,
	})

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	poolCfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	transfersStore := storepg.NewStore(storepg.NewStoreConfig(
		storepg.WithEventsTable("transfers.events"),
		storepg.WithStreamHeadsTable("transfers.stream_heads"),
	))
	ledgerStore := storepg.NewStore(storepg.NewStoreConfig(
		storepg.WithEventsTable("ledger.events"),
		storepg.WithStreamHeadsTable("ledger.stream_heads"),
	))

	gz, err := snapshot.Gzip()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init snapshot gzip: %w", err)
	}
	encTrans := transferspers.NewEncryptedSnapshotTransformer(keyStore, env)
	transfersSnap, err := snappg.NewStore(snappg.NewStoreConfig(
		snappg.WithSnapshotsTable("transfers.snapshots"),
	))
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init transfers snapshot store: %w", err)
	}
	ledgerSnap, err := snappg.NewStore(snappg.NewStoreConfig(
		snappg.WithSnapshotsTable("ledger.snapshots"),
	))
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init ledger snapshot store: %w", err)
	}

	tCodec, err := transferspers.NewTransferEventCodec()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init transfer eventmap codec: %w", err)
	}
	tCodecAdapter := transferspers.NewEventCodecAdapter(tCodec, keyStore, env)

	tHandlers := transferscqrs.NewHandlers(pool, transfersStore, transfersSnap, []snapshot.PayloadTransformer{gz, encTrans}, tCodecAdapter, keyStore)
	lHandlers := ledgercqrs.NewHandlers(pool, ledgerStore, ledgerSnap)

	combinedClassifier := func(err error) error {
		if mapped := transferscqrs.ErrorClassifier()(err); mapped != nil {
			return mapped
		}
		return ledgercqrs.ErrorClassifier()(err)
	}

	obsCmdMW, err := command.ObservabilityMiddleware()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init command observability middleware: %w", err)
	}
	classifierMW, err := command.ErrorClassifierMiddleware(combinedClassifier)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init error classifier middleware: %w", err)
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		RetryIf: func(err error) bool {
			return errors.Is(err, store.ErrOptimisticConcurrency) ||
				errors.Is(err, encryption.ErrKeyConflict) ||
				errors.Is(err, encryption.ErrKeyExists)
		},
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init command retry middleware: %w", err)
	}

	cmdBus, err := command.NewBus(
		command.WithMiddleware(
			obsCmdMW,
			command.DisallowNestedCommandMiddleware(),
			classifierMW,
			retryMW,
		),
	)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init command bus: %w", err)
	}

	command.Register(cmdBus, command.Func[*transfercmd.InitiateTransfer](tHandlers.HandleInitiateTransfer))
	command.Register(cmdBus, command.Func[*transfercmd.RecordSettlementCallback](tHandlers.HandleRecordSettlementCallback))
	command.Register(cmdBus, command.Func[*ledgercmd.OpenAccount](lHandlers.HandleOpenAccount))
	command.Register(cmdBus, command.Func[*ledgercmd.PostSettlementEntry](lHandlers.HandlePostSettlementEntry))

	obsQMW, err := query.ObservabilityMiddleware()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init query observability middleware: %w", err)
	}
	qBus, err := query.NewBus(
		query.WithMiddleware(
			obsQMW,
			query.DisallowInCommandMiddleware(),
		),
	)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init query bus: %w", err)
	}

	tReader := transfersproj.NewReader(pool)
	lReader := ledgerproj.NewReader(pool)

	query.Register(qBus, query.Func[*transferq.GetTransfer, *transferq.TransferView](func(ctx context.Context, q *transferq.GetTransfer) (*transferq.TransferView, error) {
		return tReader.GetTransfer(ctx, q.GetTransferId())
	}))
	query.Register(qBus, query.Func[*transferq.ListTransfers, *transferq.ListTransfersResponse](func(ctx context.Context, q *transferq.ListTransfers) (*transferq.ListTransfersResponse, error) {
		items, err := tReader.ListTransfers(ctx, q.GetLimit())
		if err != nil {
			return nil, err
		}
		return &transferq.ListTransfersResponse{Transfers: items}, nil
	}))
	query.Register(qBus, query.Func[*ledgerq.GetAccount, *ledgerq.AccountView](func(ctx context.Context, q *ledgerq.GetAccount) (*ledgerq.AccountView, error) {
		return lReader.GetAccount(ctx, q.GetAccountId())
	}))
	query.Register(qBus, query.Func[*ledgerq.ListAccounts, *ledgerq.ListAccountsResponse](func(ctx context.Context, q *ledgerq.ListAccounts) (*ledgerq.ListAccountsResponse, error) {
		items, err := lReader.ListAccounts(ctx, q.GetLimit())
		if err != nil {
			return nil, err
		}
		return &ledgerq.ListAccountsResponse{Accounts: items}, nil
	}))
	query.Register(qBus, query.Func[*ledgerq.ListLedgerEntries, *ledgerq.ListLedgerEntriesResponse](func(ctx context.Context, q *ledgerq.ListLedgerEntries) (*ledgerq.ListLedgerEntriesResponse, error) {
		items, err := lReader.ListLedgerEntries(ctx, q.GetTransferId(), q.GetAccountId(), q.GetLimit())
		if err != nil {
			return nil, err
		}
		return &ledgerq.ListLedgerEntriesResponse{Entries: items}, nil
	}))

	return &App{
		Pool:           pool,
		CommandBus:     cmdBus,
		QueryBus:       qBus,
		TransfersStore: transfersStore,
		LedgerStore:    ledgerStore,
		TransfersCodec: tCodecAdapter,
		Env:            env,
		KeyStore:       keyStore,
		Logger:         cfg.Logger,
	}, nil
}

// Close releases PostgreSQL pool resources.
func (a *App) Close() {
	if a.Pool != nil {
		a.Pool.Close()
	}
}

// RunWorker starts the transfers JetStream relay daemon and the ledger NATS JetStream subscriber router.
func RunWorker(ctx context.Context, app *App, natsURL string) error {
	if natsURL == "" {
		return errors.New("NATS_URL is required")
	}
	nc, err := nats.Connect(natsURL, nats.RetryOnFailedConnect(true), nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()

	if _, err := ledgermsg.EnsureJetStream(nc); err != nil {
		return fmt.Errorf("ensure jetstream streams: %w", err)
	}

	wmLogger := watermill.NewSlogLogger(app.Logger)
	pub, err := ledgermsg.NewPublisher(natsURL, wmLogger)
	if err != nil {
		return fmt.Errorf("init nats publisher: %w", err)
	}
	defer func() { _ = pub.Close() }()

	sub, err := ledgermsg.NewSubscriber(ctx, natsURL, "ledger_settlement_sub", wmLogger)
	if err != nil {
		return fmt.Errorf("init nats subscriber: %w", err)
	}
	defer func() { _ = sub.Close() }()

	router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return fmt.Errorf("init watermill router: %w", err)
	}

	poisonMW, err := middleware.PoisonQueueWithFilter(pub, ledgermsg.PoisonSubject, func(err error) bool {
		return command.IsRejected(err)
	})
	if err != nil {
		return fmt.Errorf("init poison middleware: %w", err)
	}

	settlementSub := ledgersub.NewTransferSettledSubscriber(app.CommandBus, app.Logger)
	h := router.AddConsumerHandler(
		"ledger.transfer_settled",
		transferspub.TopicTransferSettledV1,
		sub,
		settlementSub.Handle,
	)
	h.AddMiddleware(
		poisonMW,
		middleware.Retry{
			MaxRetries:      5,
			InitialInterval: 100 * time.Millisecond,
			MaxInterval:     2 * time.Second,
			ShouldRetry: func(params middleware.RetryParams) bool {
				return !errors.Is(params.Err, context.Canceled) &&
					!errors.Is(params.Err, context.DeadlineExceeded) &&
					!command.IsRejected(params.Err)
			},
		}.Middleware,
		middleware.Recoverer,
	)

	relay := transfersreact.NewTransferSettledRelay(app.Pool, app.TransfersCodec, pub, app.Logger)
	reg := consumer.NewRegistry()
	if err := reg.AddReactor(relay, consumer.OnEventTypes("TransferSettled"), consumer.WithStartFromBeginning()); err != nil {
		return fmt.Errorf("register relay reactor: %w", err)
	}

	daemon, err := consumer.New(
		app.Pool,
		app.TransfersStore,
		reg,
		consumer.WithInstancesTable("transfers.consumer_instances"),
		consumer.WithAssignmentsTable("transfers.consumer_assignments"),
		consumer.WithCheckpointsTable("transfers.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("transfers.consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
	)
	if err != nil {
		return fmt.Errorf("init transfers consumer daemon: %w", err)
	}

	errCh := make(chan error, 2)
	go func() {
		if err := daemon.Start(ctx); err != nil {
			errCh <- fmt.Errorf("consumer daemon: %w", err)
		}
	}()
	go func() {
		if err := router.Run(ctx); err != nil {
			errCh <- fmt.Errorf("watermill router: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
		daemon.Stop()
		_ = router.Close()
		return nil
	case err := <-errCh:
		daemon.Stop()
		_ = router.Close()
		return err
	}
}
