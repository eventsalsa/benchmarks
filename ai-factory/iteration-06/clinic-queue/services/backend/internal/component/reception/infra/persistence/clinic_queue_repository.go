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

	"clinicqueue/internal/component/reception/domain"
)

// ClinicQueueHooks carries transaction-scoped guards invoked around a queue decision.
type ClinicQueueHooks struct {
	BeforeDecide func(ctx context.Context, tx pgx.Tx, id string) error
}

// ClinicQueueRepository executes ClinicQueue decisions, appends, inline
// projections, and periodic snapshots inside one explicit transaction.
type ClinicQueueRepository struct {
	db        cqrspostgres.TxBeginner
	events    *cqrspostgres.EventRepository[any]
	snapshots *snapshot.Repository[domain.ClinicQueue]
}

// NewClinicQueueRepository constructs the reception ClinicQueue aggregate repository.
func NewClinicQueueRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	snapshotStore snapshot.Store,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	projections []cqrspostgres.Projection,
) (*ClinicQueueRepository, error) {
	if db == nil || keys == nil || env == nil {
		panic("reception persistence: db, keys, and envelope are required")
	}
	reader, ok := eventStore.(store.StreamReader)
	if !ok {
		return nil, errors.New("reception persistence: event store must implement store.StreamReader")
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
		StreamType:  ClinicQueueStreamType,
		Projections: projections,
	})
	if err != nil {
		return nil, err
	}
	snaps, err := snapshot.NewRepository[domain.ClinicQueue](
		reader,
		snapshotStore,
		newClinicQueueSnapshotConfig(codec),
	)
	if err != nil {
		return nil, err
	}
	return &ClinicQueueRepository{db: db, events: events, snapshots: snaps}, nil
}

// Execute loads ClinicQueue state, runs decide, appends emitted events with
// inline projections, and snapshots when the every-10-events policy triggers.
func (r *ClinicQueueRepository) Execute(
	ctx context.Context,
	id string,
	decide func(state domain.ClinicQueue) ([]any, error),
	hooks ClinicQueueHooks,
) (domain.ClinicQueue, error) {
	var final domain.ClinicQueue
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
			state = domain.EvolveClinicQueue(state, events[i])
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
		return domain.ClinicQueue{}, err
	}
	return final, nil
}
