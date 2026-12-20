package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain"
)

const StreamTypeTriageTicket = "triage_ticket"

type TriageRepository struct {
	repo *cqrspostgres.EventRepository[any]
}

func NewTriageRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	codec cqrspostgres.EventCodec[any],
	projections []cqrspostgres.Projection,
) (*TriageRepository, error) {
	repo, err := cqrspostgres.NewEventRepository[any](cqrspostgres.EventRepositoryConfig[any]{
		DB:          db,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  StreamTypeTriageTicket,
		Projections: projections,
	})
	if err != nil {
		return nil, err
	}
	return &TriageRepository{repo: repo}, nil
}

func (r *TriageRepository) Load(ctx context.Context, id string) ([]any, int64, error) {
	return r.repo.Load(ctx, id)
}

func (r *TriageRepository) Append(ctx context.Context, id string, expectedVersion int64, events []any) error {
	return r.repo.Append(ctx, id, expectedVersion, events)
}

func (r *TriageRepository) LoadTx(ctx context.Context, tx pgx.Tx, id string) ([]any, int64, error) {
	return r.repo.LoadTx(ctx, tx, id)
}

func (r *TriageRepository) AppendTx(ctx context.Context, tx pgx.Tx, id string, expectedVersion int64, events []any) error {
	return r.repo.AppendTx(ctx, tx, id, expectedVersion, events)
}

func (r *TriageRepository) GetTicketStream(ctx context.Context, tx pgx.Tx, ticketID string) (domain.TriageTicket, error) {
	events, _, err := r.repo.LoadTx(ctx, tx, ticketID)
	if err != nil {
		return domain.TriageTicket{}, err
	}
	state := domain.Initial(ticketID)
	for i := range events {
		state = domain.Evolve(state, events[i])
	}
	return state, nil
}
