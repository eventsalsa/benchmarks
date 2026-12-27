// Command server is the REST API entrypoint for treasury-ledger.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	"github.com/example/treasury-ledger/services/backend/internal/config"
	"github.com/example/treasury-ledger/services/backend/internal/delivery"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

const (
	readHeaderTimeout = 5 * time.Second
	apiPoolMaxConns   = 12
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.LoadServerConfig(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rwPool, err := bootstrap.OpenPool(ctx, cfg.WriteDatabaseURL.Value(), apiPoolMaxConns)
	if err != nil {
		return err
	}
	defer rwPool.Close()

	roPool, err := bootstrap.OpenPool(ctx, cfg.ReadDatabaseURL.Value(), apiPoolMaxConns)
	if err != nil {
		return err
	}
	defer roPool.Close()

	transfersRW, err := schemaiso.NewRoleScopedPool(rwPool, "transfers_rw")
	if err != nil {
		return err
	}
	transfersRO, err := schemaiso.NewRoleScopedPool(roPool, "transfers_ro")
	if err != nil {
		return err
	}
	ledgerRW, err := schemaiso.NewRoleScopedPool(rwPool, "ledger_rw")
	if err != nil {
		return err
	}
	ledgerRO, err := schemaiso.NewRoleScopedPool(roPool, "ledger_ro")
	if err != nil {
		return err
	}

	env, err := bootstrap.NewEnvelope(cfg.KEK)
	if err != nil {
		return err
	}
	hasher, err := bootstrap.NewBlindIndexHasher(cfg.BlindIndexKey)
	if err != nil {
		return err
	}

	var (
		cmdBus   *command.Bus
		queryBus *query.Bus
	)
	app := fx.New(
		fx.NopLogger,
		fx.Supply(env, hasher),
		fx.Provide(
			fx.Annotate(func() cqrspostgres.TxBeginner { return transfersRW }, fx.ResultTags(`name:"transfers_rw_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return transfersRO }, fx.ResultTags(`name:"transfers_ro_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return ledgerRW }, fx.ResultTags(`name:"ledger_rw_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return ledgerRO }, fx.ResultTags(`name:"ledger_ro_db"`)),
			fx.Annotate(func() int { return cfg.TransferSnapshot }, fx.ResultTags(`name:"transfer_snapshot_every"`)),
			fx.Annotate(func() int64 { return cfg.TransferApprovalThresholdMinor }, fx.ResultTags(`name:"transfer_approval_threshold_minor"`)),
			fx.Annotate(func() int { return cfg.AccountSnapshot }, fx.ResultTags(`name:"account_snapshot_every"`)),
			fx.Annotate(func() int { return cfg.JournalSnapshot }, fx.ResultTags(`name:"journal_snapshot_every"`)),
			bootstrap.NewCommandBus,
			bootstrap.NewQueryBus,
		),
		bootstrap.TransfersModule,
		bootstrap.LedgerModule,
		fx.Populate(&cmdBus, &queryBus),
	)
	if err = app.Start(ctx); err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = app.Stop(stopCtx)
	}()

	secHandler, err := delivery.NewSecurityHandler(delivery.JWTConfig{
		HS256Secret: []byte(cfg.Auth.HS256Secret.Value()),
		RS256PubKey: cfg.Auth.RS256PubKey,
		ExpectedIss: cfg.Auth.ExpectedIss,
		ExpectedAud: cfg.Auth.ExpectedAud,
	})
	if err != nil {
		return err
	}
	webhookHandler, err := delivery.NewWebhookHandler(
		[]byte(cfg.WebhookSigningSecret.Value()),
		cfg.WebhookSkewWindow,
		cmdBus,
	)
	if err != nil {
		return err
	}
	apiHandler := delivery.NewHandler(cmdBus, queryBus, func(rCtx context.Context) error {
		return checkReady(rCtx, rwPool, roPool)
	})
	httpHandler, err := delivery.NewHTTPHandler(apiHandler, secHandler, webhookHandler)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpHandler,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server starting", "addr", cfg.HTTPAddr)
		if listenErr := srv.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			errCh <- listenErr
		}
		close(errCh)
	}()

	select {
	case listenErr := <-errCh:
		return listenErr
	case <-ctx.Done():
		logger.Info("server shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func checkReady(ctx context.Context, rwPool, roPool *pgxpool.Pool) error {
	if err := rwPool.Ping(ctx); err != nil {
		return err
	}
	return roPool.Ping(ctx)
}
