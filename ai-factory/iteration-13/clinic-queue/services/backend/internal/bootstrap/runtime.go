package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
	"golang.org/x/sync/errgroup"

	"eventsalsa.dev/consumer"

	"github.com/example/clinic-queue/services/backend/internal/config"
)

const (
	defaultPoolMaxConns = 12
	readyWaitTimeout    = 15 * time.Second
)

// DBPools owns the isolated PostgreSQL pools aligned with CQRS and per-BC worker roles.
type DBPools struct {
	AppRW               *pgxpool.Pool
	AppRO               *pgxpool.Pool
	ReceptionWorker     *pgxpool.Pool
	ConsultationsWorker *pgxpool.Pool
}

// Readiness tracks whether all background daemons and routers have reached ready state.
type Readiness struct {
	ready atomic.Bool
}

// IsReady reports whether the server is ready to serve traffic.
func (r *Readiness) IsReady() bool { return r.ready.Load() }

// SetReady sets the readiness state.
func (r *Readiness) SetReady(v bool) { r.ready.Store(v) }

func openPool(ctx context.Context, dsn string, maxConns int32) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse pool DSN: %w", err)
	}
	pc.MaxConns = maxConns
	// PgBouncer transaction-pooling safe: never use statement caching.
	pc.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping pool: %w", err)
	}
	return pool, nil
}

func newDBPools(lc fx.Lifecycle, cfg config.ServerConfig) (*DBPools, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if cfg.RunMigrationsOnStartup && cfg.MigrationsDatabaseURL.Value() != "" {
		if err := RunMigrations(ctx, cfg.MigrationsDatabaseURL.Value()); err != nil {
			return nil, fmt.Errorf("run startup migrations: %w", err)
		}
	}

	rw, err := openPool(ctx, cfg.DatabaseURL.Value(), defaultPoolMaxConns)
	if err != nil {
		return nil, fmt.Errorf("app_rw pool: %w", err)
	}
	ro, err := openPool(ctx, cfg.DatabaseROURL.Value(), defaultPoolMaxConns)
	if err != nil {
		rw.Close()
		return nil, fmt.Errorf("app_ro pool: %w", err)
	}
	recW, err := openPool(ctx, cfg.ReceptionWorkerDatabaseURL.Value(), defaultPoolMaxConns)
	if err != nil {
		rw.Close()
		ro.Close()
		return nil, fmt.Errorf("reception_worker pool: %w", err)
	}
	conW, err := openPool(ctx, cfg.ConsultationsWorkerDatabaseURL.Value(), defaultPoolMaxConns)
	if err != nil {
		rw.Close()
		ro.Close()
		recW.Close()
		return nil, fmt.Errorf("consultations_worker pool: %w", err)
	}

	pools := &DBPools{
		AppRW:               rw,
		AppRO:               ro,
		ReceptionWorker:     recW,
		ConsultationsWorker: conW,
	}
	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			pools.AppRW.Close()
			pools.AppRO.Close()
			pools.ReceptionWorker.Close()
			pools.ConsultationsWorker.Close()
			return nil
		},
	})
	return pools, nil
}

type runtimeParams struct {
	fx.In
	Lifecycle  fx.Lifecycle
	Shutdowner fx.Shutdowner
	Logger     *slog.Logger
	Readiness  *Readiness
	RecDaemon  *consumer.Daemon `name:"reception_daemon"`
	ConDaemon  *consumer.Daemon `name:"consultations_daemon"`
	RecRouter  *message.Router  `name:"reception_router"`
	ConRouter  *message.Router  `name:"consultations_router"`
}

func startWorkers(p runtimeParams) {
	var (
		cancel context.CancelFunc
		g      *errgroup.Group
	)
	p.Lifecycle.Append(fx.Hook{
		OnStart: func(startCtx context.Context) error {
			var runCtx context.Context
			runCtx, cancel = context.WithCancel(context.Background())
			g, runCtx = errgroup.WithContext(runCtx)

			g.Go(func() error {
				if err := p.RecDaemon.Start(runCtx); err != nil && !errors.Is(err, context.Canceled) {
					p.Logger.Error("reception daemon exited", "error", err)
					_ = p.Shutdowner.Shutdown()
					return fmt.Errorf("reception daemon: %w", err)
				}
				return nil
			})
			g.Go(func() error {
				if err := p.ConDaemon.Start(runCtx); err != nil && !errors.Is(err, context.Canceled) {
					p.Logger.Error("consultations daemon exited", "error", err)
					_ = p.Shutdowner.Shutdown()
					return fmt.Errorf("consultations daemon: %w", err)
				}
				return nil
			})
			g.Go(func() error {
				if err := p.RecRouter.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
					p.Logger.Error("reception router exited", "error", err)
					_ = p.Shutdowner.Shutdown()
					return fmt.Errorf("reception router: %w", err)
				}
				return nil
			})
			g.Go(func() error {
				if err := p.ConRouter.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
					p.Logger.Error("consultations router exited", "error", err)
					_ = p.Shutdowner.Shutdown()
					return fmt.Errorf("consultations router: %w", err)
				}
				return nil
			})

			readyCtx, cancelReady := context.WithTimeout(startCtx, readyWaitTimeout)
			defer cancelReady()
			if err := p.RecDaemon.WaitReady(readyCtx); err != nil {
				cancel()
				return fmt.Errorf("reception daemon readiness: %w", err)
			}
			if err := p.ConDaemon.WaitReady(readyCtx); err != nil {
				cancel()
				return fmt.Errorf("consultations daemon readiness: %w", err)
			}
			select {
			case <-p.RecRouter.Running():
			case <-readyCtx.Done():
				cancel()
				return fmt.Errorf("reception router readiness: %w", readyCtx.Err())
			}
			select {
			case <-p.ConRouter.Running():
			case <-readyCtx.Done():
				cancel()
				return fmt.Errorf("consultations router readiness: %w", readyCtx.Err())
			}
			p.Readiness.SetReady(true)
			p.Logger.Info("all background daemons and JetStream routers ready")
			return nil
		},
		OnStop: func(_ context.Context) error {
			p.Readiness.SetReady(false)
			if cancel != nil {
				cancel()
			}
			_ = p.RecRouter.Close()
			_ = p.ConRouter.Close()
			if g != nil {
				if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
					return err
				}
			}
			return nil
		},
	})
}
