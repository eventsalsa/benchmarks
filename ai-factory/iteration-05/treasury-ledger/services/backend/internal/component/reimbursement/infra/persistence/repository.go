package persistence

import (
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
)

type Repository struct {
	adapter persistence.Adapter[domain.State, any]
}

func NewRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	projection cqrspostgres.Projection,
) (*Repository, error) {
	codec, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return nil, err
	}
	repo, err := cqrspostgres.NewEventRepository[any](cqrspostgres.EventRepositoryConfig[any]{
		DB:          db,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  domain.StreamType,
		Projections: []cqrspostgres.Projection{projection},
	})
	if err != nil {
		return nil, err
	}
	adapter := persistence.FromEventRepository(repo, persistence.Decider[domain.State, any]{
		Initial: domain.Initial,
		Evolve:  domain.Evolve,
	})
	return &Repository{adapter: adapter}, nil
}

func (r *Repository) Adapter() persistence.Adapter[domain.State, any] {
	return r.adapter
}
