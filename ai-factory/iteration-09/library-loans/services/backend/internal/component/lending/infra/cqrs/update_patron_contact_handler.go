package cqrs

import (
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
)

func updatePatronContactHandler(deps Dependencies) commandHandler[publiccommands.UpdatePatronContact] {
	cfg := patronStateConfig(deps)
	return newHandler(cfg, func(cmd publiccommands.UpdatePatronContact) string { return cmd.PatronID }, func(state domain.PatronState, cmd publiccommands.UpdatePatronContact) ([]eventsv1.Event, error) {
		return domain.DecideUpdatePatronContact(state, domain.UpdatePatronContact{
			PatronID:  cmd.PatronID,
			Email:     cmd.Email,
			Phone:     cmd.Phone,
			UpdatedAt: cmd.UpdatedAt,
		})
	})
}
