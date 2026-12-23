package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
)

type translatedHandler[P any, D any] struct {
	toDomain func(P) D
	inner    command.Handler[D]
}

func (h *translatedHandler[P, D]) Handle(ctx context.Context, cmd P) error {
	return h.inner.Handle(ctx, h.toDomain(cmd))
}
