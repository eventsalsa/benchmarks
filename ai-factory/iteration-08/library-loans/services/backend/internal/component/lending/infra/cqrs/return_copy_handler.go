package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
)

// NewReturnCopyHandler adapts the public ReturnCopy command to the Copy aggregate.
func NewReturnCopyHandler(writer *persistence.CopyWriter) (command.Handler[commands.ReturnCopy], error) {
	return cqrspersistence.NewCommandHandler[domain.Copy, domain.CopyEvent, commands.ReturnCopy](
		writer.Adapter(),
		func(cmd commands.ReturnCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.ReturnCopy) ([]domain.CopyEvent, error) {
			return domain.DecideReturnCopy(state, domain.ReturnCopy{
				CopyID:     cmd.CopyID,
				PatronID:   cmd.PatronID,
				ReturnRef:  cmd.ReturnRef,
				ReturnedAt: cmd.ReturnedAt,
			})
		},
	)
}
