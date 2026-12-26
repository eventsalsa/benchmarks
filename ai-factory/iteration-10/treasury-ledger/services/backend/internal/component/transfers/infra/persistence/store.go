package persistence

import (
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain"
)

const (
	EventsTable          = "transfers.events"
	StreamHeadsTable     = "transfers.stream_heads"
	SnapshotsTable       = "transfers.snapshots"
	SnapshotFrequency    = 3
	SnapshotSchemaVer    = 1
	ConsumerInstances    = "transfers.consumer_instances"
	ConsumerAssignments  = "transfers.consumer_assignments"
	ConsumerCheckpoints  = "transfers.consumer_checkpoints"
	ConsumerLeaderLeases = "transfers.consumer_leader_leases"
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

func NewSnapshotConfig(snapStore *snapshotpostgres.Store, env *envelope.Envelope, keyStore *encpostgres.Store) (*cqrspostgres.SnapshotConfig[domain.Transfer], error) {
	gz, err := snapshot.Gzip()
	if err != nil {
		return nil, fmt.Errorf("create gzip snapshot transformer: %w", err)
	}
	policy, err := snapshot.EveryNEvents(SnapshotFrequency)
	if err != nil {
		return nil, fmt.Errorf("create transfer snapshot policy: %w", err)
	}
	return &cqrspostgres.SnapshotConfig[domain.Transfer]{
		Store:         snapStore,
		Codec:         snapshot.JSON[domain.Transfer](),
		Policy:        policy,
		SchemaVersion: SnapshotSchemaVer,
		Transformers: []snapshot.PayloadTransformer{
			gz,
			NewSnapshotEncryptTransformer(env, keyStore),
		},
	}, nil
}
