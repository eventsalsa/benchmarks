package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

func NewListLateFeesHandler(
	read *persistence.LateFeeReadQueries,
) query.Handler[queries.ListLateFees, *queries.LateFeeList] {
	return query.Func[queries.ListLateFees, *queries.LateFeeList](
		func(ctx context.Context, _ queries.ListLateFees) (*queries.LateFeeList, error) {
			return read.ListLateFees(ctx)
		},
	)
}

func NewGetLateFeeHandler(
	read *persistence.LateFeeReadQueries,
) query.Handler[queries.GetLateFee, *queries.LateFeeView] {
	return query.Func[queries.GetLateFee, *queries.LateFeeView](
		func(ctx context.Context, cmd queries.GetLateFee) (*queries.LateFeeView, error) {
			return read.GetLateFee(ctx, cmd.LoanID)
		},
	)
}
