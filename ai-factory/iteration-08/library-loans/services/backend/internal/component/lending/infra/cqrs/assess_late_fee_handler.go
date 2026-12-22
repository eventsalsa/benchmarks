package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
)

// NewAssessLateFeeHandler adapts the public AssessLateFee command to the LateFee aggregate.
func NewAssessLateFeeHandler(writer *persistence.LateFeeWriter) (command.Handler[commands.AssessLateFee], error) {
	return cqrspersistence.NewCommandHandler[domain.LateFee, domain.LateFeeEvent, commands.AssessLateFee](
		writer.Adapter(),
		func(cmd commands.AssessLateFee) string { return cmd.FeeID },
		func(state domain.LateFee, cmd commands.AssessLateFee) ([]domain.LateFeeEvent, error) {
			return domain.DecideAssessLateFee(state, domain.AssessLateFee{
				FeeID:       cmd.FeeID,
				CopyID:      cmd.CopyID,
				PatronID:    cmd.PatronID,
				ReturnRef:   cmd.ReturnRef,
				DaysLate:    cmd.DaysLate,
				AmountCents: cmd.AmountCents,
				AssessedAt:  cmd.AssessedAt,
			})
		},
	)
}
