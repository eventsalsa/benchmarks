package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"clinicqueue/internal/component/consultation/domain"
)

// ConsultationHooks carries optional transaction-scoped guards.
type ConsultationHooks struct {
	BeforeDecide func(ctx context.Context, tx pgx.Tx, id string) error
}

// ConsultationRepository executes Consultation decisions, appends, inline
// projections, and periodic snapshots inside one explicit transaction.
type ConsultationRepository struct {
	db        cqrspostgres.TxBeginner
	events    *cqrspostgres.EventRepository[any]
	snapshots *snapshot.Repository[domain.Consultation]
}

// NewConsultationRepository constructs the consultation aggregate repository.
func NewConsultationRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	snapshotStore snapshot.Store,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	projections []cqrspostgres.Projection,
) (*ConsultationRepository, error) {
	if db == nil || keys == nil || env == nil {
		panic("consultation persistence: db, keys, and envelope are required")
	}
	reader, ok := eventStore.(store.StreamReader)
	if !ok {
		return nil, errors.New("consultation persistence: event store must implement store.StreamReader")
	}
	codec, err := NewEventCodec(CodecDeps{Keys: keys, Env: env})
	if err != nil {
		return nil, err
	}
	events, err := cqrspostgres.NewEventRepository[any](cqrspostgres.EventRepositoryConfig[any]{
		DB:          db,
		EventStore:  eventStore,
		Reader:      reader,
		Codec:       codec,
		StreamType:  ConsultationStreamType,
		Projections: projections,
	})
	if err != nil {
		return nil, err
	}
	snaps, err := snapshot.NewRepository[domain.Consultation](
		reader,
		snapshotStore,
		snapshot.RepositoryConfig[domain.Consultation]{
			Codec:       NewConsultationSnapshotCodec(keys, env),
			Initializer: domain.InitialConsultation,
			ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.Consultation, persisted []store.PersistedEvent) (domain.Consultation, error) {
				decoded, err := codec.Decode(ctx, tx, persisted)
				if err != nil {
					return state, err
				}
				for i := range decoded {
					state = domain.EvolveConsultation(state, decoded[i])
				}
				return state, nil
			},
			StreamType:             ConsultationStreamType,
			SchemaVersion:          1,
			SkipStreamVerification: true,
		},
	)
	if err != nil {
		return nil, err
	}
	return &ConsultationRepository{db: db, events: events, snapshots: snaps}, nil
}

// Execute loads Consultation state, runs decide, appends emitted events with
// inline projections, and snapshots when the every-10-events policy triggers.
func (r *ConsultationRepository) Execute(
	ctx context.Context,
	id string,
	decide func(state domain.Consultation) ([]any, error),
	hooks ConsultationHooks,
) (domain.Consultation, error) {
	var final domain.Consultation
	err := cqrspostgres.InTx(ctx, r.db, func(ctx context.Context, tx pgx.Tx) error {
		res, err := r.snapshots.Load(ctx, tx, id)
		if err != nil {
			return err
		}
		if hooks.BeforeDecide != nil {
			if err := hooks.BeforeDecide(ctx, tx, id); err != nil {
				return err
			}
		}
		events, err := decide(res.State)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			final = res.State
			return nil
		}
		if err := r.events.AppendTx(ctx, tx, id, res.StreamVersion, events); err != nil {
			return err
		}
		nextVersion := res.StreamVersion + int64(len(events))
		state := res.State
		for i := range events {
			state = domain.EvolveConsultation(state, events[i])
		}
		final = state
		if res.ShouldSnapshot(snapshot.EveryNEvents(10), int64(len(events))) {
			if err := r.snapshots.Save(ctx, tx, id, nextVersion, state); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.Consultation{}, err
	}
	return final, nil
}

// LoadSnapshotResult loads the aggregate using snapshot + delta replay.
func (r *ConsultationRepository) LoadSnapshotResult(
	ctx context.Context,
	tx pgx.Tx,
	id string,
) (snapshot.Result[domain.Consultation], error) {
	return r.snapshots.Load(ctx, tx, id)
}

// SaveSnapshotState persists a snapshot at the supplied stream version.
func (r *ConsultationRepository) SaveSnapshotState(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	version int64,
	state domain.Consultation,
) error {
	return r.snapshots.Save(ctx, tx, id, version, state)
}
