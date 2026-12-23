package cqrs

import (
	cqrscommand "eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
)

func addCopyHandler(deps Dependencies) cqrscommand.Handler[publiccommands.AddCopy] {
	cfg := copyStateConfig(deps)
	return newHandler(cfg, func(cmd publiccommands.AddCopy) string { return cmd.CopyID }, func(state domain.CopyState, cmd publiccommands.AddCopy) ([]eventsv1.Event, error) {
		return domain.DecideAddCopy(state, domain.AddCopy{
			CopyID:  cmd.CopyID,
			Title:   cmd.Title,
			ISBN:    cmd.ISBN,
			AddedAt: cmd.AddedAt,
		})
	})
}
