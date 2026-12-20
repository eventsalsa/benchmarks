package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/persistence"
	cmdsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// NewCheckoutCopyHandler adapts cmdsv1.CheckoutCopy onto the domain decision function.
func NewCheckoutCopyHandler(executor *persistence.Executor) command.Handler[cmdsv1.CheckoutCopy] {
	inner := executor.CommandHandler(
		func(cmd cmdsv1.CheckoutCopy) string { return strings.TrimSpace(cmd.CopyID) },
		func(state domain.LoanCopy, cmd cmdsv1.CheckoutCopy) ([]domain.Event, error) {
			return domain.DecideCheckoutCopy(state, domain.CheckoutCopy{
				CopyID:       cmd.CopyID,
				LoanID:       cmd.LoanID,
				PatronID:     cmd.PatronID,
				CheckedOutAt: cmd.CheckedOutAt,
				DueAt:        cmd.DueAt,
			})
		},
	)
	return command.Func[cmdsv1.CheckoutCopy](func(ctx context.Context, cmd cmdsv1.CheckoutCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			return domain.ErrInvalidLoanRequest
		}
		return inner.Handle(ctx, cmd)
	})
}
