package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
)

// NewRestockCopyHandler handles internal RestockCopy disposition commands.
func NewRestockCopyHandler(executor *persistence.Executor) command.Handler[domain.RestockCopy] {
	inner := executor.CommandHandler(
		func(cmd domain.RestockCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd domain.RestockCopy) ([]domain.Event, error) {
			return domain.DecideRestockCopy(state, cmd)
		},
	)
	return command.Func[domain.RestockCopy](func(ctx context.Context, cmd domain.RestockCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidReturnCondition
		}
		return inner.Handle(ctx, cmd)
	})
}

// NewQuarantineDamagedCopyHandler handles internal QuarantineDamagedCopy disposition commands.
func NewQuarantineDamagedCopyHandler(executor *persistence.Executor) command.Handler[domain.QuarantineDamagedCopy] {
	inner := executor.CommandHandler(
		func(cmd domain.QuarantineDamagedCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd domain.QuarantineDamagedCopy) ([]domain.Event, error) {
			return domain.DecideQuarantineDamagedCopy(state, cmd)
		},
	)
	return command.Func[domain.QuarantineDamagedCopy](func(ctx context.Context, cmd domain.QuarantineDamagedCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidReturnCondition
		}
		return inner.Handle(ctx, cmd)
	})
}
