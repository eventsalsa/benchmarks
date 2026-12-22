package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
)

// NewCheckoutCopyHandler adapts the public CheckoutCopy command to the Copy aggregate.
func NewCheckoutCopyHandler(writer *persistence.CopyWriter) (command.Handler[commands.CheckoutCopy], error) {
	return cqrspersistence.NewCommandHandler[domain.Copy, domain.CopyEvent, commands.CheckoutCopy](
		writer.Adapter(),
		func(cmd commands.CheckoutCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.CheckoutCopy) ([]domain.CopyEvent, error) {
			return domain.DecideCheckoutCopy(state, domain.CheckoutCopy{
				CopyID:       cmd.CopyID,
				PatronID:     cmd.PatronID,
				CheckoutRef:  cmd.CheckoutRef,
				CheckedOutAt: cmd.CheckedOutAt,
			})
		},
	)
}
