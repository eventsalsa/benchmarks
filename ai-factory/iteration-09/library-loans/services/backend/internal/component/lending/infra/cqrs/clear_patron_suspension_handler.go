package cqrs

import (
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
)

func clearPatronSuspensionHandler(deps Dependencies) commandHandler[publiccommands.ClearPatronSuspension] {
	cfg := patronStateConfig(deps)
	return newHandler(cfg, func(cmd publiccommands.ClearPatronSuspension) string { return cmd.PatronID }, func(state domain.PatronState, cmd publiccommands.ClearPatronSuspension) ([]eventsv1.Event, error) {
		return domain.DecideClearPatronSuspension(state, domain.ClearPatronSuspension{
			PatronID:  cmd.PatronID,
			ClearedAt: cmd.ClearedAt,
		})
	})
}
