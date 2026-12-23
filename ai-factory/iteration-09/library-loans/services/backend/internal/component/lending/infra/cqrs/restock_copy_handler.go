package cqrs

import (
	cqrscommand "eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
)

func restockCopyHandler(deps Dependencies) cqrscommand.Handler[domain.RestockCopy] {
	cfg := copyStateConfig(deps)
	return newHandler(cfg, func(cmd domain.RestockCopy) string { return cmd.CopyID }, domain.DecideRestockCopy)
}
