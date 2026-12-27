// Command worker supervises both bounded-context consumer.Daemons, event-store
// relays, and NATS JetStream subscribers for treasury-ledger.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	"github.com/example/treasury-ledger/services/backend/internal/config"
)

const workerPoolMaxConns int32 = 10

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("worker exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.LoadWorkerConfig(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	transfersPool, err := bootstrap.OpenPool(ctx, cfg.TransfersWorkerDBURL.Value(), workerPoolMaxConns)
	if err != nil {
		return err
	}
	defer transfersPool.Close()

	ledgerPool, err := bootstrap.OpenPool(ctx, cfg.LedgerWorkerDBURL.Value(), workerPoolMaxConns)
	if err != nil {
		return err
	}
	defer ledgerPool.Close()

	if err = bootstrap.EnsureJetStreamStream(cfg.NATSURL); err != nil {
		return err
	}
	natsPub, err := bootstrap.NewNATSPublisher(cfg.NATSURL, logger)
	if err != nil {
		return err
	}
	defer func() { _ = natsPub.Close() }()

	settlementSub, err := bootstrap.NewNATSSubscriber(cfg.NATSURL, "ledger_settlement", logger)
	if err != nil {
		return err
	}
	defer func() { _ = settlementSub.Close() }()

	reversalSub, err := bootstrap.NewNATSSubscriber(cfg.NATSURL, "ledger_reversal", logger)
	if err != nil {
		return err
	}
	defer func() { _ = reversalSub.Close() }()

	env, err := bootstrap.NewEnvelope(cfg.KEK)
	if err != nil {
		return err
	}
	hasher, err := bootstrap.NewBlindIndexHasher(cfg.BlindIndexKey)
	if err != nil {
		return err
	}

	var (
		cmdBus          *command.Bus
		transfersWiring *bootstrap.TransfersWiring
		ledgerWiring    *bootstrap.LedgerWiring
		nilRO           cqrspostgres.TxBeginner
	)
	app := fx.New(
		fx.NopLogger,
		fx.Supply(env, hasher),
		fx.Provide(
			fx.Annotate(func() cqrspostgres.TxBeginner { return transfersPool }, fx.ResultTags(`name:"transfers_rw_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return nilRO }, fx.ResultTags(`name:"transfers_ro_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return ledgerPool }, fx.ResultTags(`name:"ledger_rw_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return nilRO }, fx.ResultTags(`name:"ledger_ro_db"`)),
			fx.Annotate(func() int { return cfg.TransferSnapshot }, fx.ResultTags(`name:"transfer_snapshot_every"`)),
			fx.Annotate(func() int64 { return 0 }, fx.ResultTags(`name:"transfer_approval_threshold_minor"`)),
			fx.Annotate(func() int { return cfg.AccountSnapshot }, fx.ResultTags(`name:"account_snapshot_every"`)),
			fx.Annotate(func() int { return cfg.JournalSnapshot }, fx.ResultTags(`name:"journal_snapshot_every"`)),
			bootstrap.NewCommandBus,
			bootstrap.NewQueryBus,
		),
		bootstrap.TransfersModule,
		bootstrap.LedgerModule,
		fx.Populate(&cmdBus, &transfersWiring, &ledgerWiring),
		fx.Invoke(func(*query.Bus) {}),
	)
	if err = app.Start(ctx); err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = app.Stop(stopCtx)
	}()

	runtime, err := bootstrap.BuildWorkerRuntime(bootstrap.WorkerRuntimeParams{
		TransfersPool:          transfersPool,
		LedgerPool:             ledgerPool,
		TransfersWiring:        transfersWiring,
		LedgerWiring:           ledgerWiring,
		CmdBus:                 cmdBus,
		Publisher:              natsPub,
		SettlementSubscriber:   settlementSub,
		ReversalSubscriber:     reversalSub,
		PaymentProviderURL:     cfg.PaymentProviderURL,
		NotificationServiceURL: cfg.NotificationServiceURL,
		HTTPTransport:          http.DefaultTransport,
		HTTPClientTimeout:      cfg.HTTPClientTimeout,
		StartFromBeginning:     true,
		Logger:                 logger,
	})
	if err != nil {
		return err
	}

	logger.Info("worker starting")
	err = runtime.Run(ctx)
	logger.Info("worker shutting down")
	return err
}
