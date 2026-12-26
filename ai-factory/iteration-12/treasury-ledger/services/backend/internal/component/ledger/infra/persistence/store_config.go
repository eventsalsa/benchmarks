package persistence

import (
	"time"

	"eventsalsa.dev/consumer"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
)

const (
	// StreamTypeAccount is the event-store stream type for Account aggregates.
	StreamTypeAccount = "Account"

	// StreamTypeJournalEntry is the event-store stream type for JournalEntry aggregates.
	StreamTypeJournalEntry = "JournalEntry"

	// AccountSnapshotEvery matches specs/ledger/ledger.choreo.
	AccountSnapshotEvery = 10

	// JournalEntrySnapshotEvery matches specs/ledger/ledger.choreo.
	JournalEntrySnapshotEvery = 5

	// SnapshotSchemaVersion is the current schema version for ledger snapshots.
	SnapshotSchemaVersion = 1
)

// StoreConfig returns the schema-qualified event store configuration for ledger.
func StoreConfig() storepostgres.StoreConfig {
	return storepostgres.StoreConfig{
		EventsTable:      "ledger.events",
		StreamHeadsTable: "ledger.stream_heads",
	}
}

// SnapshotConfig returns the schema-qualified snapshot store configuration for ledger.
func SnapshotConfig() *snapshotpostgres.StoreConfig {
	return snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("ledger.snapshots"),
	)
}

// EncryptionConfig returns the shared encryption keystore configuration.
func EncryptionConfig() encpostgres.Config {
	return encpostgres.Config{
		Schema: "infrastructure",
		Table:  "encryption_keys",
	}
}

// ConsumerOptions returns schema-qualified consumer daemon options for ledger.
func ConsumerOptions() []consumer.Option {
	return []consumer.Option{
		consumer.WithInstancesTable("ledger.consumer_instances"),
		consumer.WithAssignmentsTable("ledger.consumer_assignments"),
		consumer.WithCheckpointsTable("ledger.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("ledger.consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(100 * time.Millisecond),
	}
}
