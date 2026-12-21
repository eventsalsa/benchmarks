package persistence

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"clinicqueue/internal/component/reception/domain"
)

// PatientHooks carries transaction-scoped guards invoked around a patient decision.
type PatientHooks struct {
	BeforeAppend func(ctx context.Context, tx pgx.Tx, id string) error
}

// PatientRepository executes Patient command decisions, event appends, inline
// projections, and periodic snapshots inside one explicit transaction.
type PatientRepository struct {
	db        cqrspostgres.TxBeginner
	events    *cqrspostgres.EventRepository[any]
	snapshots *snapshot.Repository[domain.Patient]
}

// NewPatientRepository constructs the reception Patient aggregate repository.
func NewPatientRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	snapshotStore snapshot.Store,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	projections []cqrspostgres.Projection,
) (*PatientRepository, error) {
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
		StreamType:  PatientStreamType,
		Projections: projections,
	})
	if err != nil {
		return nil, err
	}
	snaps, err := snapshot.NewRepository[domain.Patient](
		reader,
		snapshotStore,
		newPatientSnapshotConfig(codec, keys, env),
	)
	if err != nil {
		return nil, err
	}
	return &PatientRepository{db: db, events: events, snapshots: snaps}, nil
}

// PatientExecution reports the final aggregate state and whether any event was
// appended and committed.
type PatientExecution struct {
	State   domain.Patient
	Emitted bool
}

// Execute loads Patient state, runs decide, appends emitted events with inline
// projections, and saves a snapshot when the every-10-events policy triggers.
func (r *PatientRepository) Execute(
	ctx context.Context,
	id string,
	decide func(state domain.Patient) ([]any, error),
	hooks PatientHooks,
) (domain.Patient, error) {
	exec, err := r.ExecuteOutcome(ctx, id, decide, hooks)
	return exec.State, err
}

// ExecuteOutcome behaves like Execute and reports whether an event was
// appended and committed, allowing callers to run post-commit side effects.
func (r *PatientRepository) ExecuteOutcome(
	ctx context.Context,
	id string,
	decide func(state domain.Patient) ([]any, error),
	hooks PatientHooks,
) (PatientExecution, error) {
	execution := PatientExecution{}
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
			state = domain.EvolvePatient(state, events[i])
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
		return PatientExecution{}, err
	}
	return execution, nil
}

// LoadSnapshotResult loads the aggregate using snapshot + delta replay.
func (r *PatientRepository) LoadSnapshotResult(
	ctx context.Context,
	tx pgx.Tx,
	id string,
) (snapshot.Result[domain.Patient], error) {
	return r.snapshots.Load(ctx, tx, id)
}

// SaveSnapshotState persists a snapshot at the supplied stream version.
func (r *PatientRepository) SaveSnapshotState(
	ctx context.Context,
	tx pgx.Tx,
	id string,
	version int64,
	state domain.Patient,
) error {
	return r.snapshots.Save(ctx, tx, id, version, state)
}

// IsContactUniqueViolation reports whether err is a PostgreSQL unique violation
// on the patient email or phone blind-index columns.
func IsContactUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	if pgErr.Code != "23505" {
		return false
	}
	return strings.Contains(pgErr.ConstraintName, "email_bidx") ||
		strings.Contains(pgErr.ConstraintName, "phone_bidx")
}
