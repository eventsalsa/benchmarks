package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	cmdsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// NewClearDamagedCopyHandler adapts cmdsv1.ClearDamagedCopy onto the domain decision function.
func NewClearDamagedCopyHandler(executor *persistence.Executor) command.Handler[cmdsv1.ClearDamagedCopy] {
	inner := executor.CommandHandler(
		func(cmd cmdsv1.ClearDamagedCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd cmdsv1.ClearDamagedCopy) ([]domain.Event, error) {
			return domain.DecideClearDamagedCopy(state, domain.ClearDamagedCopy{
				CopyID:    cmd.CopyID,
				ClearedBy: cmd.ClearedBy,
				Notes:     cmd.Notes,
				ClearedAt: cmd.ClearedAt,
			})
		},
	)
	return command.Func[cmdsv1.ClearDamagedCopy](func(ctx context.Context, cmd cmdsv1.ClearDamagedCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidClearance
		}
		return inner.Handle(ctx, cmd)
	})
}
