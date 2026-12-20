package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
)

// Executor runs one LoanCopy command per pgx transaction with OCC, inline projection,
// and transactional outbox publishing.
type Executor struct {
	pool       *pgxpool.Pool
	projection ProjectionWriter
	sink       EventSink
}

// NewExecutor composes an aggregate executor from its database pool and transactional writers.
func NewExecutor(pool *pgxpool.Pool, projection ProjectionWriter, sink EventSink) *Executor {
	return &Executor{
		pool:       pool,
		projection: projection,
		sink:       sink,
	}
}

// CommandHandler returns a command.Handler[C] backed by persistence.NewAdapter and
// persistence.NewCommandHandler inside a single explicit transaction.
func (e *Executor) CommandHandler[C any](
	idOf func(C) string,
	decide func(domain.LoanCopy, C) ([]domain.Event, error),
) command.Handler[C] {
	return command.Func[C](func(ctx context.Context, cmd C) error {
		return pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
			repo := NewLoanCopyRepository(tx)
			adapter := persistence.NewAdapter[domain.LoanCopy, domain.Event](
				func(execCtx context.Context, id string, decideFn func(domain.LoanCopy) ([]domain.Event, error)) error {
					state, version, err := repo.Load(execCtx, id)
					if errors.Is(err, persistence.ErrNotFound) {
						state = domain.Initial(id)
						version = 0
					} else if err != nil {
						return err
					}

					events, err := decideFn(state)
					if err != nil {
						return err
					}
					if len(events) == 0 {
						return nil
					}

					nextState := state
					for _, event := range events {
						nextState = domain.Evolve(nextState, event)
					}
					if err := repo.Save(execCtx, id, version, nextState); err != nil {
						return err
					}
					if err := e.projection.Apply(execCtx, tx, nextState, events); err != nil {
						return err
					}
					return e.sink.Publish(execCtx, tx, id, events)
				},
			)

			handler, err := persistence.NewCommandHandler[domain.LoanCopy, domain.Event, C](adapter, idOf, decide)
			if err != nil {
				return err
			}
			return handler.Handle(ctx, cmd)
		})
	})
}
