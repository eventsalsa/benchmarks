// Package bootstrap composes the clinic-queue backend via Uber fx without owning
// business rules or transport routes.
package bootstrap

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
)

// Pools holds least-privilege PostgreSQL pools and per-BC SET LOCAL ROLE wrappers.
type Pools struct {
	AppRW               *pgxpool.Pool
	AppRO               *pgxpool.Pool
	ReceptionWorker     *pgxpool.Pool
	ConsultationsWorker *pgxpool.Pool

	ReceptionRW     *schemaiso.RoleScopedPool
	ReceptionRO     *schemaiso.RoleScopedPool
	ConsultationsRW *schemaiso.RoleScopedPool
	ConsultationsRO *schemaiso.RoleScopedPool
}

// NewPools initializes PgBouncer-compatible pools (QueryExecModeExec) with worker headroom.
func NewPools(ctx context.Context, cfg config.ServerConfig) (*Pools, error) {
	appRW, err := openPool(ctx, cfg.AppRWDBURL.Expose(), 20)
	if err != nil {
		return nil, fmt.Errorf("open app_rw pool: %w", err)
	}
	appRO, err := openPool(ctx, cfg.AppRODBURL.Expose(), 20)
	if err != nil {
		appRW.Close()
		return nil, fmt.Errorf("open app_ro pool: %w", err)
	}
	recWorker, err := openPool(ctx, cfg.ReceptionWorkerDBURL.Expose(), 8)
	if err != nil {
		appRW.Close()
		appRO.Close()
		return nil, fmt.Errorf("open reception_worker pool: %w", err)
	}
	conWorker, err := openPool(ctx, cfg.ConsultationsWorkerURL.Expose(), 8)
	if err != nil {
		appRW.Close()
		appRO.Close()
		recWorker.Close()
		return nil, fmt.Errorf("open consultations_worker pool: %w", err)
	}

	recRW, err := schemaiso.NewRoleScopedPool(appRW, "reception_rw")
	if err != nil {
		return nil, closeAllAndWrap(err, appRW, appRO, recWorker, conWorker)
	}
	recRO, err := schemaiso.NewRoleScopedPool(appRO, "reception_ro")
	if err != nil {
		return nil, closeAllAndWrap(err, appRW, appRO, recWorker, conWorker)
	}
	conRW, err := schemaiso.NewRoleScopedPool(appRW, "consultations_rw")
	if err != nil {
		return nil, closeAllAndWrap(err, appRW, appRO, recWorker, conWorker)
	}
	conRO, err := schemaiso.NewRoleScopedPool(appRO, "consultations_ro")
	if err != nil {
		return nil, closeAllAndWrap(err, appRW, appRO, recWorker, conWorker)
	}

	return &Pools{
		AppRW:               appRW,
		AppRO:               appRO,
		ReceptionWorker:     recWorker,
		ConsultationsWorker: conWorker,
		ReceptionRW:         recRW,
		ReceptionRO:         recRO,
		ConsultationsRW:     conRW,
		ConsultationsRO:     conRO,
	}, nil
}

// Close closes every pool owned by Pools.
func (p *Pools) Close() {
	if p == nil {
		return
	}
	p.AppRW.Close()
	p.AppRO.Close()
	p.ReceptionWorker.Close()
	p.ConsultationsWorker.Close()
}

func openPool(ctx context.Context, dsn string, maxConns int32) (*pgxpool.Pool, error) {
	pcfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	pcfg.MaxConns = maxConns
	pcfg.MinConns = 1
	pcfg.MaxConnLifetime = 30 * time.Minute
	pcfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	if pcfg.ConnConfig.RuntimeParams == nil {
		pcfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	pcfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"

	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func closeAllAndWrap(err error, pools ...*pgxpool.Pool) error {
	for _, p := range pools {
		p.Close()
	}
	return err
}
