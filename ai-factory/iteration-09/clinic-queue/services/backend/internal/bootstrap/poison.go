package bootstrap

import (
	"context"

	consmessaging "clinicqueue.dev/backend/internal/component/consultation/infra/messaging"
)

type PoisonMessage = consmessaging.PoisonMessage

func (a *App) ListPoisonMessages(ctx context.Context, limit int) ([]PoisonMessage, error) {
	return a.messaging.router.PoisonStore().List(ctx, limit)
}

func (a *App) ReplayPoison(ctx context.Context, id string) (int, error) {
	return a.messaging.router.PoisonReplayer().Replay(ctx, id)
}
