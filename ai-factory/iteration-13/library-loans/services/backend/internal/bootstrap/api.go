package bootstrap

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	auditdomain "github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditpersist "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	auditproj "github.com/example/library-loans/services/backend/internal/component/audit/infra/projections"

	billingdomain "github.com/example/library-loans/services/backend/internal/component/billing/domain"
	billingcqrs "github.com/example/library-loans/services/backend/internal/component/billing/infra/cqrs"
	billingpersist "github.com/example/library-loans/services/backend/internal/component/billing/infra/persistence"
	billingproj "github.com/example/library-loans/services/backend/internal/component/billing/infra/projections"

	catalogdomain "github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogmsg "github.com/example/library-loans/services/backend/internal/component/catalog/infra/messaging"
	catalogpersist "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	catalogproj "github.com/example/library-loans/services/backend/internal/component/catalog/infra/projections"

	lendingdomain "github.com/example/library-loans/services/backend/internal/component/lending/domain"
	lendingcqrs "github.com/example/library-loans/services/backend/internal/component/lending/infra/cqrs"
	lendingmsg "github.com/example/library-loans/services/backend/internal/component/lending/infra/messaging"
	lendingpersist "github.com/example/library-loans/services/backend/internal/component/lending/infra/persistence"
	lendingproj "github.com/example/library-loans/services/backend/internal/component/lending/infra/projections"

	patronsdomain "github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patronsmsg "github.com/example/library-loans/services/backend/internal/component/patrons/infra/messaging"
	patronspersist "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	patronsproj "github.com/example/library-loans/services/backend/internal/component/patrons/infra/projections"

	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// PoolSet holds the separate NOINHERIT CQRS read-write and read-only pools.
type PoolSet struct {
	RW *pgxpool.Pool
	RO *pgxpool.Pool
}

// ScopedDBs holds transaction-scoped RoleScopedPool wrappers per bounded context.
type ScopedDBs struct {
	PatronsRW *schemaiso.RoleScopedPool
	PatronsRO *schemaiso.RoleScopedPool
	CatalogRW *schemaiso.RoleScopedPool
	CatalogRO *schemaiso.RoleScopedPool
	LendingRW *schemaiso.RoleScopedPool
	LendingRO *schemaiso.RoleScopedPool
	BillingRW *schemaiso.RoleScopedPool
	BillingRO *schemaiso.RoleScopedPool
	AuditRW   *schemaiso.RoleScopedPool
	AuditRO   *schemaiso.RoleScopedPool
}

// APIAdapters exposes every state adapter so integration tests can decorate real production adapters.
type APIAdapters struct {
	Patrons           persistence.Adapter[patronsdomain.Patron, any]
	Books             persistence.Adapter[catalogdomain.Book, any]
	Copies            persistence.Adapter[catalogdomain.Copy, any]
	CopyStore         *catalogpersist.CopyStore
	Loans             persistence.Adapter[lendingdomain.Loan, any]
	Standings         persistence.Adapter[lendingdomain.PatronStanding, any]
	StandingStore     *lendingpersist.StandingStore
	Availability      persistence.Adapter[lendingdomain.CopyAvailability, any]
	AvailabilityStore *lendingpersist.AvailabilityStore
	Fines             persistence.Adapter[billingdomain.Fine, any]
	AuditEntries      persistence.Adapter[auditdomain.AuditEntry, any]
}

// CommandBusParams collects optional inner command middlewares via fx value groups.
type CommandBusParams struct {
	fx.In
	InnerMiddlewares []command.Middleware `group:"command_middleware"`
}

// ReadyChecker verifies PostgreSQL and NATS connectivity for /readyz.
type ReadyChecker func(ctx context.Context) error

type patronsPostEraseDLQ struct {
	db  *schemaiso.RoleScopedPool
	dlq *dlqpostgres.DLQ
}

func (h patronsPostEraseDLQ) OnErased(ctx context.Context, patronID string) error {
	return schemaiso.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		_, err := h.dlq.ScrubBySubject(txCtx, tx, patronID)
		return err
	})
}

// NewScopedDBs wraps app_rw and app_ro with per-BC SET LOCAL ROLE pools.
func NewScopedDBs(pools PoolSet) (ScopedDBs, error) {
	var s ScopedDBs
	var err error
	if s.PatronsRW, err = schemaiso.NewRoleScopedPool(pools.RW, "patrons_rw"); err != nil {
		return s, err
	}
	if s.PatronsRO, err = schemaiso.NewRoleScopedPool(pools.RO, "patrons_ro"); err != nil {
		return s, err
	}
	if s.CatalogRW, err = schemaiso.NewRoleScopedPool(pools.RW, "catalog_rw"); err != nil {
		return s, err
	}
	if s.CatalogRO, err = schemaiso.NewRoleScopedPool(pools.RO, "catalog_ro"); err != nil {
		return s, err
	}
	if s.LendingRW, err = schemaiso.NewRoleScopedPool(pools.RW, "lending_rw"); err != nil {
		return s, err
	}
	if s.LendingRO, err = schemaiso.NewRoleScopedPool(pools.RO, "lending_ro"); err != nil {
		return s, err
	}
	if s.BillingRW, err = schemaiso.NewRoleScopedPool(pools.RW, "billing_rw"); err != nil {
		return s, err
	}
	if s.BillingRO, err = schemaiso.NewRoleScopedPool(pools.RO, "billing_ro"); err != nil {
		return s, err
	}
	if s.AuditRW, err = schemaiso.NewRoleScopedPool(pools.RW, "audit_rw"); err != nil {
		return s, err
	}
	if s.AuditRO, err = schemaiso.NewRoleScopedPool(pools.RO, "audit_ro"); err != nil {
		return s, err
	}
	return s, nil
}

// NewAPIAdapters builds all real production persistence adapters.
func NewAPIAdapters(
	dbs ScopedDBs,
	crypto patronspersist.CryptoDeps,
	wmLogger watermill.LoggerAdapter,
) (APIAdapters, error) {
	patronsDLQ, err := NewDLQStore("patrons")
	if err != nil {
		return APIAdapters{}, err
	}
	patronsAdapter := patronspersist.NewPatronAdapter(patronspersist.PatronAdapterDeps{
		DB:       dbs.PatronsRW,
		Crypto:   crypto,
		Inline:   patronsproj.PatronSummaryProjector{},
		Outbox:   patronsmsg.OutboxWriter{Logger: wmLogger},
		OnErased: patronsPostEraseDLQ{db: dbs.PatronsRW, dlq: patronsDLQ},
	})
	catalogProj := catalogproj.CatalogProjector{}
	booksAdapter := catalogpersist.NewBookAdapter(dbs.CatalogRW, catalogProj)
	copyStore := catalogpersist.NewCopyStore(dbs.CatalogRW, catalogProj, catalogmsg.OutboxWriter{Logger: wmLogger})
	copiesAdapter := copyStore.Adapter()
	loansAdapter := lendingpersist.NewLoanAdapter(dbs.LendingRW, lendingproj.PatronLoansProjector{}, lendingmsg.OutboxWriter{Logger: wmLogger})
	standingsStore := lendingpersist.NewStandingStore(dbs.LendingRW)
	availStore := lendingpersist.NewAvailabilityStore(dbs.LendingRW)
	standingsAdapter := standingsStore.Adapter()
	availAdapter := availStore.Adapter()
	finesAdapter := billingpersist.NewFineAdapter(dbs.BillingRW, billingproj.PatronFinesProjector{})
	auditAdapter := auditpersist.NewAuditEntryAdapter(dbs.AuditRW, auditproj.ReturnAuditLogProjector{})

	return APIAdapters{
		Patrons:           patronsAdapter,
		Books:             booksAdapter,
		Copies:            copiesAdapter,
		CopyStore:         copyStore,
		Loans:             loansAdapter,
		Standings:         standingsAdapter,
		StandingStore:     standingsStore,
		Availability:      availAdapter,
		AvailabilityStore: availStore,
		Fines:             finesAdapter,
		AuditEntries:      auditAdapter,
	}, nil
}

// RegisterAllCommands registers all 5 bounded contexts' command handlers onto bus.
func RegisterAllCommands(bus *command.Bus, a APIAdapters) error {
	if err := patronscqrs.RegisterCommands(bus, a.Patrons); err != nil {
		return err
	}
	if err := catalogcqrs.RegisterCommands(bus, a.Books, a.Copies, a.CopyStore); err != nil {
		return err
	}
	if err := lendingcqrs.RegisterCommands(bus, a.Loans, a.Standings, a.Availability, lendingcqrs.SyncAppliers{
		Standings:    a.StandingStore,
		Availability: a.AvailabilityStore,
	}); err != nil {
		return err
	}
	if err := billingcqrs.RegisterCommands(bus, a.Fines); err != nil {
		return err
	}
	return auditcqrs.RegisterCommands(bus, a.AuditEntries)
}

// RegisterAllQueries registers all 5 bounded contexts' query handlers onto bus.
func RegisterAllQueries(bus *query.Bus, dbs ScopedDBs, crypto patronspersist.CryptoDeps) error {
	if err := patronscqrs.RegisterQueries(bus, dbs.PatronsRO, crypto); err != nil {
		return err
	}
	if err := catalogcqrs.RegisterQueries(bus, dbs.CatalogRO); err != nil {
		return err
	}
	if err := lendingcqrs.RegisterQueries(bus, dbs.LendingRO); err != nil {
		return err
	}
	if err := billingcqrs.RegisterQueries(bus, dbs.BillingRO); err != nil {
		return err
	}
	return auditcqrs.RegisterQueries(bus, dbs.AuditRO)
}

// APIModule provides Uber fx bindings for cmd/api with decoratable seams.
func APIModule() fx.Option {
	return fx.Options(
		fx.Provide(
			msgkit.NewWatermillSlogLogger,
			func(lc fx.Lifecycle, cfg config.Config) (PoolSet, error) {
				opts := PoolOptions{
					MaxConns:      cfg.PoolMaxConns,
					MinConns:      cfg.PoolMinConns,
					IdleTxTimeout: cfg.IdleTxTimeout,
				}
				rw, err := NewPool(context.Background(), cfg.DatabaseRWURL.Expose(), opts)
				if err != nil {
					return PoolSet{}, fmt.Errorf("connect rw pool: %w", err)
				}
				ro, err := NewPool(context.Background(), cfg.DatabaseROURL.Expose(), opts)
				if err != nil {
					rw.Close()
					return PoolSet{}, fmt.Errorf("connect ro pool: %w", err)
				}
				lc.Append(fx.Hook{
					OnStop: func(context.Context) error {
						ro.Close()
						rw.Close()
						return nil
					},
				})
				return PoolSet{RW: rw, RO: ro}, nil
			},
			func(lc fx.Lifecycle, cfg config.Config) (*nats.Conn, error) {
				conn, err := msgkit.ConnectNATS(cfg.NATSURL)
				if err != nil {
					return nil, fmt.Errorf("connect nats: %w", err)
				}
				if _, err := msgkit.EnsureJetStreamStream(conn, cfg.NATSStreamName); err != nil {
					conn.Close()
					return nil, err
				}
				lc.Append(fx.Hook{
					OnStop: func(context.Context) error {
						conn.Close()
						return nil
					},
				})
				return conn, nil
			},
			NewScopedDBs,
			NewPatronsCrypto,
			NewAPIAdapters,
			func(p CommandBusParams) (*command.Bus, error) {
				return NewCommandBus(ClassifyAllErrors, IsRetryableCommandError, p.InnerMiddlewares...)
			},
			NewQueryBus,
			func(pools PoolSet, nc *nats.Conn) ReadyChecker {
				return func(ctx context.Context) error {
					c, cancel := context.WithTimeout(ctx, 2*time.Second)
					defer cancel()
					if err := pools.RW.Ping(c); err != nil {
						return fmt.Errorf("rw db ping: %w", err)
					}
					if err := pools.RO.Ping(c); err != nil {
						return fmt.Errorf("ro db ping: %w", err)
					}
					if !nc.IsConnected() {
						return fmt.Errorf("nats not connected")
					}
					return nil
				}
			},
		),
		fx.Invoke(RegisterAllCommands, RegisterAllQueries),
	)
}
