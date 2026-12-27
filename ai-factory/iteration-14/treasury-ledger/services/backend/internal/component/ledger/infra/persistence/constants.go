package persistence

// Schema, stream, and bounded-context constants for ledger.
const (
	BoundedContextName     = "ledger"
	StreamTypeAccount      = "account"
	StreamTypeJournalEntry = "journal_entry"

	EventsTable              = "ledger.events"
	StreamHeadsTable         = "ledger.stream_heads"
	SnapshotsTable           = "ledger.snapshots"
	ConsumerInstancesTable   = "ledger.consumer_instances"
	ConsumerAssignmentsTable = "ledger.consumer_assignments"
	ConsumerCheckpointsTable = "ledger.consumer_checkpoints"
	ConsumerLeaderLeasesTbl  = "ledger.consumer_leader_leases"
	DLQEntriesTable          = "ledger.dlq_entries"
	DLQArchiveTable          = "ledger.dlq_archive"
	AccountBalancesTable     = "ledger.account_balances"
	JournalEntriesTable      = "ledger.journal_entries"
	JournalLinesTable        = "ledger.journal_lines"

	SnapshotEveryAccount      = 10
	SnapshotEveryJournalEntry = 5
	SnapshotSchemaVersion     = 1
)
