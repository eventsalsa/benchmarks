package cqrs

import (
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
)

func registerPatronHandler(deps Dependencies) commandHandler[publiccommands.RegisterPatron] {
	cfg := patronStateConfig(deps)
	return newHandler(cfg, func(cmd publiccommands.RegisterPatron) string { return cmd.PatronID }, func(state domain.PatronState, cmd publiccommands.RegisterPatron) ([]eventsv1.Event, error) {
		return domain.DecideRegisterPatron(state, domain.RegisterPatron{
			PatronID:     cmd.PatronID,
			FullName:     cmd.FullName,
			Email:        cmd.Email,
			Phone:        cmd.Phone,
			RegisteredAt: cmd.RegisteredAt,
		})
	})
}
