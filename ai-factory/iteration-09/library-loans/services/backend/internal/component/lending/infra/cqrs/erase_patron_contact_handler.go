package cqrs

import (
	"context"

	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
)

func erasePatronContactHandler(deps Dependencies) commandHandler[publiccommands.ErasePatronContact] {
	cfg := patronStateConfig(deps)
	cfg.PostCommit = func(context.Context, []eventsv1.Event) {
		deps.Crypto.Keyring.Invalidate()
	}
	return newHandler(cfg, func(cmd publiccommands.ErasePatronContact) string { return cmd.PatronID }, func(state domain.PatronState, cmd publiccommands.ErasePatronContact) ([]eventsv1.Event, error) {
		return domain.DecideErasePatronContact(state, domain.ErasePatronContact{
			PatronID: cmd.PatronID,
			ErasedAt: cmd.ErasedAt,
		})
	})
}
