package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

func NewListCatalogCopiesHandler(
	read *persistence.CatalogReadQueries,
) query.Handler[queries.ListCatalogCopies, *queries.CatalogCopyList] {
	return query.Func[queries.ListCatalogCopies, *queries.CatalogCopyList](
		func(ctx context.Context, _ queries.ListCatalogCopies) (*queries.CatalogCopyList, error) {
			return read.ListCatalogCopies(ctx)
		},
	)
}

func NewGetCatalogCopyHandler(
	read *persistence.CatalogReadQueries,
) query.Handler[queries.GetCatalogCopy, *queries.CatalogCopyView] {
	return query.Func[queries.GetCatalogCopy, *queries.CatalogCopyView](
		func(ctx context.Context, cmd queries.GetCatalogCopy) (*queries.CatalogCopyView, error) {
			return read.GetCatalogCopy(ctx, cmd.CopyID)
		},
	)
}
