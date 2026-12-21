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

// KioskHooks carries transaction-scoped guards invoked around a kiosk decision.
type KioskHooks struct {
	BeforeAppend func(ctx context.Context, tx pgx.Tx, id string) error
}

// KioskExecution reports the final kiosk state and whether an event was
// appended and committed.
type KioskExecution struct {
	State   domain.KioskSession
	Emitted bool
}

// KioskRepository executes KioskSession decisions, appends, inline projections,
// and periodic metadata snapshots inside one explicit transaction.
type KioskRepository struct {
	db        cqrspostgres.TxBeginner
	events    *cqrspostgres.EventRepository[any]
	snapshots *snapshot.Repository[domain.KioskSession]
}

// NewKioskRepository constructs the reception KioskSession aggregate repository.
func NewKioskRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	snapshotStore snapshot.Store,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	projections []cqrspostgres.Projection,
) (*KioskRepository, error) {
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
		StreamType:  KioskSessionStreamType,
		Projections: projections,
	})
	if err != nil {
		return nil, err
	}
	snaps, err := snapshot.NewRepository[domain.KioskSession](
		reader,
		snapshotStore,
		newKioskSessionSnapshotConfig(),
	)
	if err != nil {
		return nil, err
	}
	return &KioskRepository{db: db, events: events, snapshots: snaps}, nil
}

// Execute loads KioskSession state, runs decide, appends emitted events with
// inline projections, and snapshots when the every-10-events policy triggers.
func (r *KioskRepository) Execute(
	ctx context.Context,
	id string,
	decide func(state domain.KioskSession) ([]any, error),
	hooks KioskHooks,
) (KioskExecution, error) {
	execution := KioskExecution{}
	err := cqrspostgres.InTx(ctx, r.db, func(ctx context.Context, tx pgx.Tx) error {
		res, err := r.snapshots.Load(ctx, tx, id)
		if err != nil {
			return err
		}
		events, err := decide(res.State)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			execution.State = res.State
			return nil
		}
		if hooks.BeforeAppend != nil {
			if err := hooks.BeforeAppend(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := r.events.AppendTx(ctx, tx, id, res.StreamVersion, events); err != nil {
			return err
		}
		nextVersion := res.StreamVersion + int64(len(events))
		state := res.State
		for i := range events {
			state = domain.EvolveKioskSession(state, events[i])
		}
		execution.State = state
		if res.ShouldSnapshot(snapshot.EveryNEvents(10), int64(len(events))) {
			if err := r.snapshots.Save(ctx, tx, id, nextVersion, state); err != nil {
				return err
			}
		}
		execution.Emitted = true
		return nil
	})
	if err != nil {
		return KioskExecution{}, err
	}
	return execution, nil
}
