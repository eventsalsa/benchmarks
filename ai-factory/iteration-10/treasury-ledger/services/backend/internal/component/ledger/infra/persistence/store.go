package persistence

import (
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
)

const (
	StreamTypeJournalEntry = "JournalEntry"
	EventsTable            = "ledger.events"
	StreamHeadsTable       = "ledger.stream_heads"
	SnapshotsTable         = "ledger.snapshots"
	SnapshotFrequency      = 5
	SnapshotSchemaVer      = 1
	ConsumerInstances      = "ledger.consumer_instances"
	ConsumerAssignments    = "ledger.consumer_assignments"
	ConsumerCheckpoints    = "ledger.consumer_checkpoints"
	ConsumerLeaderLeases   = "ledger.consumer_leader_leases"
)

func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      EventsTable,
		StreamHeadsTable: StreamHeadsTable,
	})
}

func NewSnapshotStore() (*snapshotpostgres.Store, error) {
	return snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: SnapshotsTable,
	})
}

func NewSnapshotConfig(snapStore *snapshotpostgres.Store) (*cqrspostgres.SnapshotConfig[domain.JournalEntry], error) {
	policy, err := snapshot.EveryNEvents(SnapshotFrequency)
	if err != nil {
		return nil, fmt.Errorf("create ledger snapshot policy: %w", err)
	}
	return &cqrspostgres.SnapshotConfig[domain.JournalEntry]{
		Store:         snapStore,
		Codec:         snapshot.JSON[domain.JournalEntry](),
		Policy:        policy,
		SchemaVersion: SnapshotSchemaVer,
	}, nil
}
