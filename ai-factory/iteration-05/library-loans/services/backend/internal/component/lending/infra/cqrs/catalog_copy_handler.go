package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	cmdsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// NewCatalogCopyHandler adapts cmdsv1.CatalogCopy onto the domain decision function.
func NewCatalogCopyHandler(executor *persistence.Executor) command.Handler[cmdsv1.CatalogCopy] {
	inner := executor.CommandHandler(
		func(cmd cmdsv1.CatalogCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd cmdsv1.CatalogCopy) ([]domain.Event, error) {
			return domain.DecideCatalogCopy(state, domain.CatalogCopy{
				CopyID:      cmd.CopyID,
				ISBN:        cmd.ISBN,
				Title:       cmd.Title,
				CatalogedBy: cmd.CatalogedBy,
				CatalogedAt: cmd.CatalogedAt,
			})
		},
	)
	return command.Func[cmdsv1.CatalogCopy](func(ctx context.Context, cmd cmdsv1.CatalogCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidCopyMetadata
		}
		return inner.Handle(ctx, cmd)
	})
}
