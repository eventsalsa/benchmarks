package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

func NewListReservationsHandler(
	read *persistence.ReservationReadQueries,
) query.Handler[queries.ListReservations, *queries.ReservationList] {
	return query.Func[queries.ListReservations, *queries.ReservationList](
		func(ctx context.Context, _ queries.ListReservations) (*queries.ReservationList, error) {
			return read.ListReservations(ctx)
		},
	)
}

func NewGetReservationHandler(
	read *persistence.ReservationReadQueries,
) query.Handler[queries.GetReservation, *queries.ReservationView] {
	return query.Func[queries.GetReservation, *queries.ReservationView](
		func(ctx context.Context, cmd queries.GetReservation) (*queries.ReservationView, error) {
			return read.GetReservation(ctx, cmd.ReservationID)
		},
	)
}
