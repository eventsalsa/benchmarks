package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
)

// AggregateConfig configures an Event-Sourced aggregate store with snapshots and inline projections.
type AggregateConfig[S any, E any] struct {
	Initial       func(id string) S
	Evolve        func(state S, event E) S
	DB            cqrspostgres.TxBeginner
	EventStore    store.EventStore
	StreamType    string
	Codec         cqrspostgres.EventCodec[E]
	SnapshotStore snapshot.Store
	SnapshotCodec snapshot.Codec[S]
	Projections   []cqrspostgres.Projection
}

// WriteHooks customizes a single write transaction.
type WriteHooks[S any, E any] struct {
	BeforeDecide func(ctx context.Context, tx pgx.Tx, id string, state S) error
	BeforeAppend func(ctx context.Context, tx pgx.Tx, id string, events []E) error
	SkipSnapshot func(events []E) bool
	AfterCommit  func()
}

// AggregateStore loads and commits one Event-Sourced aggregate stream.
type AggregateStore[S any, E any] struct {
	initial      func(id string) S
	evolve       func(state S, event E) S
	db           cqrspostgres.TxBeginner
	eventRepo    *cqrspostgres.EventRepository[E]
	snapshotRepo *snapshot.Repository[S]
	policy       snapshot.Policy
}

func NewAggregateStore[S any, E any](cfg AggregateConfig[S, E]) (*AggregateStore[S, E], error) {
	reader, ok := cfg.EventStore.(store.StreamReader)
	if !ok {
		return nil, cqrspostgres.ErrNilStreamReader
	}
	eventRepo, err := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[E]{
		DB:          cfg.DB,
		EventStore:  cfg.EventStore,
		Reader:      reader,
		Codec:       cfg.Codec,
		StreamType:  cfg.StreamType,
		Projections: cfg.Projections,
	})
	if err != nil {
		return nil, err
	}
	policy := snapshot.EveryNEvents(5)
	snapshotRepo, err := snapshot.NewRepository(reader, cfg.SnapshotStore, snapshot.RepositoryConfig[S]{
		StreamType:             cfg.StreamType,
		SchemaVersion:          1,
		Initializer:            cfg.Initial,
		Codec:                  cfg.SnapshotCodec,
		SkipStreamVerification: true,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state S, events []store.PersistedEvent) (S, error) {
			decoded, decodeErr := cfg.Codec.Decode(ctx, tx, events)
			if decodeErr != nil {
				var zero S
				return zero, decodeErr
			}
			for i := range decoded {
				state = cfg.Evolve(state, decoded[i])
			}
			return state, nil
		},
	})
	if err != nil {
		return nil, err
	}
	return &AggregateStore[S, E]{
		initial:      cfg.Initial,
		evolve:       cfg.Evolve,
		db:           cfg.DB,
		eventRepo:    eventRepo,
		snapshotRepo: snapshotRepo,
		policy:       policy,
	}, nil
}

func (s *AggregateStore[S, E]) Load(ctx context.Context, id string) (S, int64, error) {
	var state S
	var version int64
	err := cqrspostgres.InReadTx(ctx, s.db, func(txCtx context.Context, tx pgx.Tx) error {
		res, loadErr := s.snapshotRepo.Load(txCtx, tx, id)
		if loadErr != nil {
			return loadErr
		}
		state = res.State
		version = res.StreamVersion
		return nil
	})
	if err != nil {
		var zero S
		return zero, 0, err
	}
	return state, version, nil
}

func (s *AggregateStore[S, E]) Write(
	ctx context.Context,
	id string,
	decide func(state S) ([]E, error),
	hooks WriteHooks[S, E],
) error {
	err := cqrspostgres.InTx(ctx, s.db, func(txCtx context.Context, tx pgx.Tx) error {
		res, loadErr := s.snapshotRepo.Load(txCtx, tx, id)
		if loadErr != nil {
			return loadErr
		}
		if hooks.BeforeDecide != nil {
			if hookErr := hooks.BeforeDecide(txCtx, tx, id, res.State); hookErr != nil {
				return hookErr
			}
		}
		events, decideErr := decide(res.State)
		if decideErr != nil {
			return decideErr
		}
		if len(events) == 0 {
			return nil
		}
		if hooks.BeforeAppend != nil {
			if hookErr := hooks.BeforeAppend(txCtx, tx, id, events); hookErr != nil {
				return hookErr
			}
		}
		if appendErr := s.eventRepo.AppendTx(txCtx, tx, id, res.StreamVersion, events); appendErr != nil {
			return appendErr
		}
		if hooks.SkipSnapshot != nil && hooks.SkipSnapshot(events) {
			return nil
		}
		if !res.ShouldSnapshot(s.policy, int64(len(events))) {
			return nil
		}
		nextState := res.State
		for i := range events {
			nextState = s.evolve(nextState, events[i])
		}
		nextVersion := res.StreamVersion + int64(len(events))
		return s.snapshotRepo.Save(txCtx, tx, id, nextVersion, nextState)
	})
	if err != nil {
		return err
	}
	if hooks.AfterCommit != nil {
		hooks.AfterCommit()
	}
	return nil
}
