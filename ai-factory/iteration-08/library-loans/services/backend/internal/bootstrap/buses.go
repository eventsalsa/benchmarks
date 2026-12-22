package bootstrap

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	lendingcqrs "example.com/library-loans/services/backend/internal/component/lending/infra/cqrs"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

func newCommandBus(middlewares ...command.Middleware) (*command.Bus, error) {
	chain := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	chain = append(chain, middlewares...)
	chain = append(chain, command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 5,
		BaseBackoff: 5 * time.Millisecond,
		MaxBackoff:  100 * time.Millisecond,
		RetryIf: func(err error) bool {
			return errors.Is(err, cqrspersistence.ErrConcurrencyConflict)
		},
	}))
	return command.NewBus(
		command.WithErrorClassifier(lendingcqrs.ClassifyError),
		command.WithMiddleware(chain...),
	)
}

func newQueryBus() (*query.Bus, error) {
	return query.NewBus(
		query.WithMiddleware(
			query.ObservabilityMiddleware(),
			query.DisallowInCommandMiddleware(),
		),
	)
}

func registerCommandHandlers(
	bus *command.Bus,
	copyWriter *persistence.CopyWriter,
	lateFeeWriter *persistence.LateFeeWriter,
) error {
	registerCopy, err := lendingcqrs.NewRegisterCopyHandler(copyWriter)
	if err != nil {
		return err
	}
	if err := command.Register(bus, registerCopy); err != nil {
		return err
	}
	checkoutCopy, err := lendingcqrs.NewCheckoutCopyHandler(copyWriter)
	if err != nil {
		return err
	}
	if err := command.Register(bus, checkoutCopy); err != nil {
		return err
	}
	returnCopy, err := lendingcqrs.NewReturnCopyHandler(copyWriter)
	if err != nil {
		return err
	}
	if err := command.Register(bus, returnCopy); err != nil {
		return err
	}
	reserveCopy, err := lendingcqrs.NewReserveCopyHandler(copyWriter)
	if err != nil {
		return err
	}
	if err := command.Register(bus, reserveCopy); err != nil {
		return err
	}
	cancelReservation, err := lendingcqrs.NewCancelReservationHandler(copyWriter)
	if err != nil {
		return err
	}
	if err := command.Register(bus, cancelReservation); err != nil {
		return err
	}
	assessLateFee, err := lendingcqrs.NewAssessLateFeeHandler(lateFeeWriter)
	if err != nil {
		return err
	}
	if err := command.Register(bus, assessLateFee); err != nil {
		return err
	}
	return nil
}

func registerQueryHandlers(bus *query.Bus, pool *pgxpool.Pool) error {
	if err := query.Register[queries.GetCatalogEntry, queries.CatalogEntry](
		bus,
		lendingcqrs.NewGetCatalogEntryHandler(pool),
	); err != nil {
		return err
	}
	if err := query.Register[queries.ListCatalog, queries.ListCatalogResult](
		bus,
		lendingcqrs.NewListCatalogHandler(pool),
	); err != nil {
		return err
	}
	if err := query.Register[queries.GetLateFee, queries.LateFeeEntry](
		bus,
		lendingcqrs.NewGetLateFeeHandler(pool),
	); err != nil {
		return err
	}
	if err := query.Register[queries.ListLateFees, queries.ListLateFeesResult](
		bus,
		lendingcqrs.NewListLateFeesHandler(pool),
	); err != nil {
		return err
	}
	if err := query.Register[queries.ListReservations, queries.ListReservationsResult](
		bus,
		lendingcqrs.NewListReservationsHandler(pool),
	); err != nil {
		return err
	}
	if err := query.Register[queries.GetPatronLateFeeSummary, queries.PatronLateFeeSummary](
		bus,
		lendingcqrs.NewGetPatronLateFeeSummaryHandler(pool),
	); err != nil {
		return err
	}
	return nil
}
