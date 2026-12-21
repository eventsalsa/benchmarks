package cqrs

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/query"

	projections "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/projections"
	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// RegisterQueryHandlers wires all lending read-model query handlers onto bus.
func RegisterQueryHandlers(bus *query.Bus, pool *pgxpool.Pool) error {
	getCopy := query.Func[queriesv1.GetCopy, *queriesv1.CopyCatalogEntry](
		func(ctx context.Context, q queriesv1.GetCopy) (*queriesv1.CopyCatalogEntry, error) {
			if !isValidUUID(q.CopyID) {
				return nil, public.ErrInvalidCopyID
			}
			var entry *queriesv1.CopyCatalogEntry
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				var readErr error
				entry, readErr = projections.ReadCopyCatalogEntry(ctx, tx, q.CopyID)
				return readErr
			})
			if err != nil {
				return nil, err
			}
			return entry, nil
		},
	)
	if err := query.Register(bus, getCopy); err != nil {
		return err
	}

	getPatronLateFees := query.Func[queriesv1.GetPatronLateFees, *queriesv1.PatronLateFeeSummary](
		func(ctx context.Context, q queriesv1.GetPatronLateFees) (*queriesv1.PatronLateFeeSummary, error) {
			if !isValidUUID(q.PatronID) {
				return nil, public.ErrInvalidPatronID
			}
			var summary *queriesv1.PatronLateFeeSummary
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				var readErr error
				summary, readErr = projections.GetPatronLateFees(ctx, tx, q.PatronID)
				return readErr
			})
			if err != nil {
				return nil, err
			}
			return summary, nil
		},
	)
	if err := query.Register(bus, getPatronLateFees); err != nil {
		return err
	}

	getReservationQueue := query.Func[queriesv1.GetReservationQueue, *queriesv1.ReservationQueueView](
		func(ctx context.Context, q queriesv1.GetReservationQueue) (*queriesv1.ReservationQueueView, error) {
			if !isValidUUID(q.CopyID) {
				return nil, public.ErrInvalidCopyID
			}
			var view *queriesv1.ReservationQueueView
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				var readErr error
				view, readErr = projections.GetReservationQueue(ctx, tx, q.CopyID)
				return readErr
			})
			if err != nil {
				return nil, err
			}
			return view, nil
		},
	)
	return query.Register(bus, getReservationQueue)
}

func isValidUUID(raw string) bool {
	if raw == "" {
		return false
	}
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed != uuid.Nil()
}
