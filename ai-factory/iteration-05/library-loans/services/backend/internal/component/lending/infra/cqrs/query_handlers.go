package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/projections"
	queriesv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// NewGetCopyHandler serves queriesv1.GetCopy from catalog_copies.
func NewGetCopyHandler(reader *projections.CatalogReader) query.Handler[queriesv1.GetCopy, queriesv1.CopyView] {
	return query.Func[queriesv1.GetCopy, queriesv1.CopyView](func(ctx context.Context, q queriesv1.GetCopy) (queriesv1.CopyView, error) {
		return reader.GetCopy(ctx, q.CopyID)
	})
}

// NewListCopiesHandler serves queriesv1.ListCopies from catalog_copies.
func NewListCopiesHandler(reader *projections.CatalogReader) query.Handler[queriesv1.ListCopies, []queriesv1.CopyView] {
	return query.Func[queriesv1.ListCopies, []queriesv1.CopyView](func(ctx context.Context, _ queriesv1.ListCopies) ([]queriesv1.CopyView, error) {
		return reader.ListCopies(ctx)
	})
}
