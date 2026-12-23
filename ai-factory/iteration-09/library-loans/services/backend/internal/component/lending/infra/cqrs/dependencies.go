package cqrs

import (
	"context"

	cqrscommand "eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type commandHandler[C any] = cqrscommand.Handler[C]

// Dependencies are the persistence and outbox ports required by command handlers.
type Dependencies struct {
	Pool   *pgxpool.Pool
	Crypto *persistence.CryptoSuite
	Outbox persistence.EventOutbox
	Store  *persistence.QueryStore
}

func newHandler[S any, C any](
	cfg persistence.StateAdapterConfig[S],
	idOf func(C) string,
	decide func(S, C) ([]eventsv1.Event, error),
) cqrscommand.Handler[C] {
	handler, err := cqrspersistence.NewCommandHandler(persistence.NewStateAdapter(cfg), idOf, decide)
	if err != nil {
		panic(err)
	}
	return cqrscommand.Func[C](func(ctx context.Context, cmd C) error {
		return translatePersistenceError(handler.Handle(ctx, cmd))
	})
}

func stateConfig[S any](
	deps Dependencies,
	newRepo func(pgx.Tx) cqrspersistence.StateRepository[S],
	initial func(string) S,
	evolve func(S, eventsv1.Event) S,
) persistence.StateAdapterConfig[S] {
	return persistence.StateAdapterConfig[S]{
		Pool:    deps.Pool,
		NewRepo: newRepo,
		Initial: initial,
		Evolve:  evolve,
		Outbox:  deps.Outbox,
	}
}
