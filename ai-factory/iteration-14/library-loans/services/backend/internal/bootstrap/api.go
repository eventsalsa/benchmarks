package bootstrap

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditdb "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	catalogdomain "github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogdb "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	finesdomain "github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finescqrs "github.com/example/library-loans/services/backend/internal/component/fines/infra/cqrs"
	finesdb "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	loansdomain "github.com/example/library-loans/services/backend/internal/component/loans/domain"
	loanscqrs "github.com/example/library-loans/services/backend/internal/component/loans/infra/cqrs"
	loansdb "github.com/example/library-loans/services/backend/internal/component/loans/infra/persistence"
	patronsdomain "github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patronsdb "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// APIPools holds the CQRS NOINHERIT write and read pools.
type APIPools struct {
	RW *pgxpool.Pool
	RO *pgxpool.Pool
}

// APIOutboxPublishers exposes per-BC outbox publishers so integration tests may decorate them with choreo trace.
type APIOutboxPublishers struct {
	Patrons outbox.Publisher
	Catalog outbox.Publisher
	Loans   outbox.Publisher
	Fines   outbox.Publisher
}

// InnerMiddlewares allows tests to inject inner command middlewares via fx value groups
// without duplicating bus constructors.
type InnerMiddlewares struct {
	fx.In
	Patrons []command.Middleware `group:"patrons_cmd_mw"`
	Catalog []command.Middleware `group:"catalog_cmd_mw"`
	Loans   []command.Middleware `group:"loans_cmd_mw"`
	Fines   []command.Middleware `group:"fines_cmd_mw"`
}

// APIAdapters exposes state adapters so integration tests may decorate them via fx.Decorate.
type APIAdapters struct {
	Patrons       persistence.Adapter[patronsdomain.Patron, any]
	Catalog       persistence.Adapter[catalogdomain.Copy, any]
	LoansCheckout persistence.Adapter[loansdb.LoanTxState, any]
	LoansReturn   persistence.Adapter[loansdomain.Loan, any]
	LoansPatron   persistence.Adapter[loansdomain.PatronEligibility, any]
	LoansCopy     persistence.Adapter[loansdomain.CopyAvailability, any]
	Fines         persistence.Adapter[finesdomain.Fine, any]
}

// APIHandlerDeps bundles all wired buses exposed by APIModule.
type APIHandlerDeps struct {
	fx.Out
	PatronsCmd *command.Bus `name:"patrons_cmd"`
	PatronsQry *query.Bus   `name:"patrons_qry"`
	CatalogCmd *command.Bus `name:"catalog_cmd"`
	CatalogQry *query.Bus   `name:"catalog_qry"`
	LoansCmd   *command.Bus `name:"loans_cmd"`
	LoansQry   *query.Bus   `name:"loans_qry"`
	FinesCmd   *command.Bus `name:"fines_cmd"`
	FinesQry   *query.Bus   `name:"fines_qry"`
	AuditQry   *query.Bus   `name:"audit_qry"`
}

// APIModule wires all bounded contexts for cmd/api without sealing seams behind fx.Private.
func APIModule() fx.Option {
	return fx.Options(
		fx.Provide(
			newAPIPools,
			newPatronsCrypto,
			newAPIOutboxPublishers,
			newAPIAdapters,
			newAPIBuses,
		),
	)
}

func newAPIPools(lc fx.Lifecycle, cfg config.APIConfig) (APIPools, error) {
	ctx := context.Background()
	rw, err := NewPGXPool(ctx, cfg.DatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		return APIPools{}, fmt.Errorf("connect rw pool: %w", err)
	}
	ro, err := NewPGXPool(ctx, cfg.ReadDatabaseURL.Expose(), cfg.DBMaxConns)
	if err != nil {
		rw.Close()
		return APIPools{}, fmt.Errorf("connect ro pool: %w", err)
	}
	lc.Append(fx.Hook{
		OnStop: func(context.Context) error {
			ro.Close()
			rw.Close()
			return nil
		},
	})
	return APIPools{RW: rw, RO: ro}, nil
}

func newPatronsCrypto(cfg config.APIConfig) (*patronsdb.Crypto, error) {
	kekBytes, err := config.DecodeBase64Key32(cfg.EncryptionKEK)
	if err != nil {
		return nil, fmt.Errorf("decode ENCRYPTION_KEK: %w", err)
	}
	bidxKey, err := config.DecodeBase64Key32(cfg.BlindIndexKey)
	if err != nil {
		return nil, fmt.Errorf("decode BLIND_INDEX_KEY: %w", err)
	}
	return patronsdb.NewCrypto(kekBytes, bidxKey)
}

func newAPIOutboxPublishers() APIOutboxPublishers {
	logger := watermill.NopLogger{}
	return APIOutboxPublishers{
		Patrons: outbox.NewSQLPublisher("patrons.outbox", "patrons_outbox_forwarder", logger),
		Catalog: outbox.NewSQLPublisher("catalog.outbox", "catalog_outbox_forwarder", logger),
		Loans:   outbox.NewSQLPublisher("loans.outbox", "loans_outbox_forwarder", logger),
		Fines:   outbox.NewSQLPublisher("fines.outbox", "fines_outbox_forwarder", logger),
	}
}

func newAPIAdapters(pools APIPools, crypto *patronsdb.Crypto, pubs APIOutboxPublishers) (APIAdapters, error) {
	patronsRW, err := schemaiso.NewRoleScopedPool(pools.RW, "patrons_rw")
	if err != nil {
		return APIAdapters{}, err
	}
	catalogRW, err := schemaiso.NewRoleScopedPool(pools.RW, "catalog_rw")
	if err != nil {
		return APIAdapters{}, err
	}
	loansRW, err := schemaiso.NewRoleScopedPool(pools.RW, "loans_rw")
	if err != nil {
		return APIAdapters{}, err
	}
	finesRW, err := schemaiso.NewRoleScopedPool(pools.RW, "fines_rw")
	if err != nil {
		return APIAdapters{}, err
	}
	return APIAdapters{
		Patrons:       patronsdb.NewAdapter(patronsRW, crypto, pubs.Patrons),
		Catalog:       catalogdb.NewAdapter(catalogRW, pubs.Catalog),
		LoansCheckout: loansdb.NewCheckoutAdapter(loansRW, pubs.Loans),
		LoansReturn:   loansdb.NewLoanAdapter(loansRW, pubs.Loans),
		LoansPatron:   loansdb.NewPatronEligibilityAdapter(loansRW),
		LoansCopy:     loansdb.NewCopyAvailabilityAdapter(loansRW),
		Fines:         finesdb.NewAdapter(finesRW, pubs.Fines),
	}, nil
}

func newAPIBuses(pools APIPools, crypto *patronsdb.Crypto, adapters APIAdapters, mws InnerMiddlewares) (APIHandlerDeps, error) {
	patronsRO, err := schemaiso.NewRoleScopedPool(pools.RO, "patrons_ro")
	if err != nil {
		return APIHandlerDeps{}, err
	}
	catalogRO, err := schemaiso.NewRoleScopedPool(pools.RO, "catalog_ro")
	if err != nil {
		return APIHandlerDeps{}, err
	}
	loansRO, err := schemaiso.NewRoleScopedPool(pools.RO, "loans_ro")
	if err != nil {
		return APIHandlerDeps{}, err
	}
	finesRO, err := schemaiso.NewRoleScopedPool(pools.RO, "fines_ro")
	if err != nil {
		return APIHandlerDeps{}, err
	}
	auditRO, err := schemaiso.NewRoleScopedPool(pools.RO, "audit_ro")
	if err != nil {
		return APIHandlerDeps{}, err
	}

	pCmd, err := cqrsbus.NewCommandBus(patronscqrs.ClassifyError, mws.Patrons...)
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := patronscqrs.RegisterCommandHandlers(pCmd, adapters.Patrons); err != nil {
		return APIHandlerDeps{}, err
	}
	pQry, err := cqrsbus.NewQueryBus()
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := patronscqrs.RegisterQueryHandlers(pQry, patronsdb.NewQueryStore(patronsRO, crypto)); err != nil {
		return APIHandlerDeps{}, err
	}

	cCmd, err := cqrsbus.NewCommandBus(catalogcqrs.ClassifyError, mws.Catalog...)
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := catalogcqrs.RegisterCommandHandlers(cCmd, adapters.Catalog); err != nil {
		return APIHandlerDeps{}, err
	}
	cQry, err := cqrsbus.NewQueryBus()
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := catalogcqrs.RegisterQueryHandlers(cQry, catalogdb.NewQueryStore(catalogRO)); err != nil {
		return APIHandlerDeps{}, err
	}

	lCmd, err := cqrsbus.NewCommandBus(loanscqrs.ClassifyError, mws.Loans...)
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := loanscqrs.RegisterCommandHandlers(lCmd, adapters.LoansCheckout, adapters.LoansReturn, adapters.LoansPatron, adapters.LoansCopy); err != nil {
		return APIHandlerDeps{}, err
	}
	lQry, err := cqrsbus.NewQueryBus()
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := loanscqrs.RegisterQueryHandlers(lQry, loansdb.NewQueryStore(loansRO)); err != nil {
		return APIHandlerDeps{}, err
	}

	fCmd, err := cqrsbus.NewCommandBus(finescqrs.ClassifyError, mws.Fines...)
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := finescqrs.RegisterCommandHandlers(fCmd, adapters.Fines); err != nil {
		return APIHandlerDeps{}, err
	}
	fQry, err := cqrsbus.NewQueryBus()
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := finescqrs.RegisterQueryHandlers(fQry, finesdb.NewQueryStore(finesRO)); err != nil {
		return APIHandlerDeps{}, err
	}

	aQry, err := cqrsbus.NewQueryBus()
	if err != nil {
		return APIHandlerDeps{}, err
	}
	if err := auditcqrs.RegisterQueryHandlers(aQry, auditdb.NewQueryStore(auditRO)); err != nil {
		return APIHandlerDeps{}, err
	}

	return APIHandlerDeps{
		PatronsCmd: pCmd,
		PatronsQry: pQry,
		CatalogCmd: cCmd,
		CatalogQry: cQry,
		LoansCmd:   lCmd,
		LoansQry:   lQry,
		FinesCmd:   fCmd,
		FinesQry:   fQry,
		AuditQry:   aQry,
	}, nil
}

// BusParams exposes the wired CQRS buses for mounting delivery servers in cmd/api.
type BusParams struct {
	fx.In
	PatronsCmd *command.Bus `name:"patrons_cmd"`
	PatronsQry *query.Bus   `name:"patrons_qry"`
	CatalogCmd *command.Bus `name:"catalog_cmd"`
	CatalogQry *query.Bus   `name:"catalog_qry"`
	LoansCmd   *command.Bus `name:"loans_cmd"`
	LoansQry   *query.Bus   `name:"loans_qry"`
	FinesCmd   *command.Bus `name:"fines_cmd"`
	FinesQry   *query.Bus   `name:"fines_qry"`
	AuditQry   *query.Bus   `name:"audit_qry"`
}
