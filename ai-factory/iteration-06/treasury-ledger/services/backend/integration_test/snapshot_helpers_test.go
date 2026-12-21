//go:build integration

package integration_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	expensesdomain "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	expensespersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
)

func newExpenseSnapshotRepo(t *testing.T) *snapshot.Repository[expensesdomain.Expense] {
	t.Helper()
	repo, err := snapshot.NewRepository[expensesdomain.Expense](
		expensespersistence.NewEventStore(),
		expensespersistence.NewSnapshotStore(),
		snapshot.RepositoryConfig[expensesdomain.Expense]{
			StreamType:    expensespersistence.StreamType,
			SchemaVersion: expensespersistence.SnapshotSchemaVersion,
			Codec:         snapshot.JSON[expensesdomain.Expense](),
			Initializer:   expensesdomain.Initial,
			ApplyBatch: func(
				_ context.Context,
				_ pgx.Tx,
				state expensesdomain.Expense,
				events []store.PersistedEvent,
			) (expensesdomain.Expense, error) {
				for _, pe := range events {
					ev, unmarshalErr := expensespersistence.FromESEvent(pe)
					if unmarshalErr != nil {
						return state, unmarshalErr
					}
					state = expensesdomain.Evolve(state, ev)
				}
				return state, nil
			},
		},
	)
	if err != nil {
		t.Fatalf("snapshot.NewRepository: %v", err)
	}
	return repo
}

func loadExpenseWithSnapshotAndReplay(
	t *testing.T,
	expenseID string,
) (snapshot.Result[expensesdomain.Expense], expensesdomain.Expense) {
	t.Helper()
	ctx := context.Background()
	tx, err := testPool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin read tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	loaded, err := newExpenseSnapshotRepo(t).Load(ctx, tx, expenseID)
	if err != nil {
		t.Fatalf("snapshot repo Load: %v", err)
	}

	full := expensesdomain.Initial(expenseID)
	stream, err := expensespersistence.NewEventStore().ReadStream(
		ctx, tx, expensespersistence.StreamType, expenseID, nil, nil,
	)
	if err != nil {
		t.Fatalf("ReadStream: %v", err)
	}
	for _, pe := range stream.Events {
		ev, unmarshalErr := expensespersistence.FromESEvent(pe)
		if unmarshalErr != nil {
			t.Fatalf("FromESEvent: %v", unmarshalErr)
		}
		full = expensesdomain.Evolve(full, ev)
	}
	return loaded, full
}

func assertExpenseSnapshotRow(t *testing.T, expenseID string) {
	t.Helper()
	snapshotCount := queryCount(t,
		`SELECT count(*) FROM expenses.snapshots
		 WHERE stream_type = $1 AND stream_id = $2 AND schema_version = $3 AND stream_version = 5`,
		expensespersistence.StreamType, expenseID, expensespersistence.SnapshotSchemaVersion,
	)
	if snapshotCount != 1 {
		t.Fatalf("schema_version %d snapshots at version 5 = %d, want 1",
			expensespersistence.SnapshotSchemaVersion, snapshotCount)
	}
}

func assertExpenseSnapshotAtVersion5(t *testing.T, expenseID string) {
	t.Helper()
	assertExpenseSnapshotRow(t, expenseID)

	loaded, full := loadExpenseWithSnapshotAndReplay(t, expenseID)
	if !loaded.SnapshotHit || loaded.SnapshotVersion != 5 || loaded.EventsReplayed != 0 ||
		loaded.SnapshotSchemaVersion != expensespersistence.SnapshotSchemaVersion {
		t.Fatalf("snapshot load = hit:%v version:%d schema:%d replayed:%d, want hit at v5 schema %d with 0 replayed",
			loaded.SnapshotHit, loaded.SnapshotVersion, loaded.SnapshotSchemaVersion,
			loaded.EventsReplayed, expensespersistence.SnapshotSchemaVersion)
	}
	if !reflect.DeepEqual(loaded.State, full) {
		t.Fatalf("snapshot state = %#v, want replay state %#v", loaded.State, full)
	}
	if full.Status != expensesdomain.StatusApproved || len(full.Receipts) != 3 {
		t.Fatalf("replayed state = status %q receipts %d, want Approved with 3 receipts",
			full.Status, len(full.Receipts))
	}
}

func assertExpenseSnapshotTailReplay(t *testing.T, expenseID string) {
	t.Helper()
	assertExpenseSnapshotRow(t, expenseID)
	loaded, full := loadExpenseWithSnapshotAndReplay(t, expenseID)
	if !loaded.SnapshotHit || loaded.SnapshotVersion != 5 || loaded.EventsReplayed != 1 ||
		loaded.SnapshotSchemaVersion != expensespersistence.SnapshotSchemaVersion {
		t.Fatalf("snapshot load = hit:%v version:%d schema:%d replayed:%d, want hit at v5 schema %d with 1 tail event",
			loaded.SnapshotHit, loaded.SnapshotVersion, loaded.SnapshotSchemaVersion,
			loaded.EventsReplayed, expensespersistence.SnapshotSchemaVersion)
	}
	if !reflect.DeepEqual(loaded.State, full) {
		t.Fatalf("snapshot+tail state = %#v, want full replay %#v", loaded.State, full)
	}
	if loaded.State.Status != expensesdomain.StatusApproved || len(loaded.State.Receipts) != 4 {
		t.Fatalf("snapshot+tail state = status %q receipts %d, want Approved with 4 receipts",
			loaded.State.Status, len(loaded.State.Receipts))
	}
}
