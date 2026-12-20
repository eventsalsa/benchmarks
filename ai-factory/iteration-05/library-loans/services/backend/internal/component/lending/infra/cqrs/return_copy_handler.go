package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	cmdsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// NewReturnCopyHandler adapts cmdsv1.ReturnCopy onto the domain decision function.
func NewReturnCopyHandler(executor *persistence.Executor) command.Handler[cmdsv1.ReturnCopy] {
	inner := executor.CommandHandler(
		func(cmd cmdsv1.ReturnCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd cmdsv1.ReturnCopy) ([]domain.Event, error) {
			return domain.DecideReturnCopy(state, domain.ReturnCopy{
				CopyID:     cmd.CopyID,
				LoanID:     cmd.LoanID,
				ReturnedBy: cmd.ReturnedBy,
				Condition:  cmd.Condition,
				ReturnedAt: cmd.ReturnedAt,
			})
		},
	)
	return command.Func[cmdsv1.ReturnCopy](func(ctx context.Context, cmd cmdsv1.ReturnCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidReturnCondition
		}
		return inner.Handle(ctx, cmd)
	})
}
