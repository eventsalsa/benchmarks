package persistence

import (
	"time"

	"eventsalsa.dev/consumer"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
)

const (
	// StreamTypeTransfer is the event-store stream type for Transfer aggregates.
	StreamTypeTransfer = "Transfer"

	// TransferSnapshotEvery matches specs/transfers/transfers.choreo.
	TransferSnapshotEvery = 5

	// TransferSnapshotSchemaVersion is the current Transfer snapshot schema version.
	TransferSnapshotSchemaVersion = 1
)

// StoreConfig returns the schema-qualified event store configuration for transfers.
func StoreConfig() storepostgres.StoreConfig {
	return storepostgres.StoreConfig{
		EventsTable:      "transfers.events",
		StreamHeadsTable: "transfers.stream_heads",
	}
}

// SnapshotConfig returns the schema-qualified snapshot store configuration for transfers.
func SnapshotConfig() *snapshotpostgres.StoreConfig {
	return snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("transfers.snapshots"),
	)
}

// EncryptionConfig returns the shared encryption keystore configuration.
func EncryptionConfig() encpostgres.Config {
	return encpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	}
}

// ConsumerOptions returns schema-qualified consumer daemon options for transfers.
func ConsumerOptions() []consumer.Option {
	return []consumer.Option{
		consumer.WithInstancesTable("transfers.consumer_instances"),
		consumer.WithAssignmentsTable("transfers.consumer_assignments"),
		consumer.WithCheckpointsTable("transfers.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("transfers.consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(100 * time.Millisecond),
	}
}
