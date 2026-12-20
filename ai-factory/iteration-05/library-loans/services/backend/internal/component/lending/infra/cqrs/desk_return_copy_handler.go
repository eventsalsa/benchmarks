package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	cmdsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// NewDeskReturnCopyHandler adapts cmdsv1.DeskReturnCopy onto the domain decision function.
func NewDeskReturnCopyHandler(executor *persistence.Executor) command.Handler[cmdsv1.DeskReturnCopy] {
	inner := executor.CommandHandler(
		func(cmd cmdsv1.DeskReturnCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd cmdsv1.DeskReturnCopy) ([]domain.Event, error) {
			return domain.DecideDeskReturnCopy(state, domain.DeskReturnCopy{
				CopyID:     cmd.CopyID,
				LoanID:     cmd.LoanID,
				ReturnedBy: cmd.ReturnedBy,
				Condition:  cmd.Condition,
				ReturnedAt: cmd.ReturnedAt,
			})
		},
	)
	return command.Func[cmdsv1.DeskReturnCopy](func(ctx context.Context, cmd cmdsv1.DeskReturnCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidReturnCondition
		}
		return inner.Handle(ctx, cmd)
	})
}
