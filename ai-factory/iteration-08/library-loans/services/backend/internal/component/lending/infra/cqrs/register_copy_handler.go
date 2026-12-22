package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
)

// NewRegisterCopyHandler adapts the public RegisterCopy command to the Copy aggregate.
func NewRegisterCopyHandler(writer *persistence.CopyWriter) (command.Handler[commands.RegisterCopy], error) {
	return cqrspersistence.NewCommandHandler[domain.Copy, domain.CopyEvent, commands.RegisterCopy](
		writer.Adapter(),
		func(cmd commands.RegisterCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.RegisterCopy) ([]domain.CopyEvent, error) {
			return domain.DecideRegisterCopy(state, domain.RegisterCopy{
				CopyID:            cmd.CopyID,
				ISBN:              cmd.ISBN,
				Title:             cmd.Title,
				DailyLateFeeCents: cmd.DailyLateFeeCents,
				MaxLoanDays:       cmd.MaxLoanDays,
			})
		},
	)
}
