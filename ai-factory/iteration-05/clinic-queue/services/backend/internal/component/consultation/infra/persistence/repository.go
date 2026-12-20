package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

const StreamTypeConsultation = "consultation"

type ConsultationRepository struct {
	repo *cqrspostgres.EventRepository[any]
}

func NewConsultationRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	codec cqrspostgres.EventCodec[any],
	projections []cqrspostgres.Projection,
) (*ConsultationRepository, error) {
	repo, err := cqrspostgres.NewEventRepository[any](cqrspostgres.EventRepositoryConfig[any]{
		DB:          db,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  StreamTypeConsultation,
		Projections: projections,
	})
	if err != nil {
		return nil, err
	}
	return &ConsultationRepository{repo: repo}, nil
}

func (r *ConsultationRepository) Load(ctx context.Context, id string) ([]any, int64, error) {
	return r.repo.Load(ctx, id)
}

func (r *ConsultationRepository) Append(ctx context.Context, id string, expectedVersion int64, events []any) error {
	return r.repo.Append(ctx, id, expectedVersion, events)
}

func (r *ConsultationRepository) LoadTx(ctx context.Context, tx pgx.Tx, id string) ([]any, int64, error) {
	return r.repo.LoadTx(ctx, tx, id)
}

func (r *ConsultationRepository) AppendTx(ctx context.Context, tx pgx.Tx, id string, expectedVersion int64, events []any) error {
	return r.repo.AppendTx(ctx, tx, id, expectedVersion, events)
}
