package persistence

import (
	"context"

	"eventsalsa.dev/cqrs"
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
	baseCodec, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return nil, err
	}
	codec := cqrspostgres.FuncEventCodec[any]{
		EncodeFunc: func(ctx context.Context, tx cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
			encoded, encodeErr := baseCodec.Encode(ctx, tx, streamType, streamID, events)
			if encodeErr != nil {
				return nil, encodeErr
			}
			obs, ok := cqrs.ObservabilityFromContext(ctx)
			if !ok || (obs.CausationID == "" && obs.TraceID == "") {
				return encoded, nil
			}
			for i := range encoded {
				if !encoded[i].CausationID.Valid && obs.CausationID != "" {
					encoded[i].CausationID = store.NullString{String: obs.CausationID, Valid: true}
				}
				if !encoded[i].TraceID.Valid && obs.TraceID != "" {
					encoded[i].TraceID = store.NullString{String: obs.TraceID, Valid: true}
				}
			}
			return encoded, nil
		},
		DecodeFunc: func(ctx context.Context, tx cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
			return baseCodec.Decode(ctx, tx, events)
		},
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
