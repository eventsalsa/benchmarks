package cqrs

import (
	cqrscommand "eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/domain"
)

func quarantineCopyHandler(deps Dependencies) cqrscommand.Handler[domain.QuarantineCopy] {
	cfg := copyStateConfig(deps)
	return newHandler(cfg, func(cmd domain.QuarantineCopy) string { return cmd.CopyID }, domain.DecideQuarantineCopy)
}
