package persistence

// Schema, stream, bounded-context, and encryption scope constants for transfers.
const (
	BoundedContextName         = "transfers"
	StreamTypeTransfer         = "transfer"
	EncryptionScopeBankDetails = "transfer_bank_details"

	EventsTable              = "transfers.events"
	StreamHeadsTable         = "transfers.stream_heads"
	SnapshotsTable           = "transfers.snapshots"
	ConsumerInstancesTable   = "transfers.consumer_instances"
	ConsumerAssignmentsTable = "transfers.consumer_assignments"
	ConsumerCheckpointsTable = "transfers.consumer_checkpoints"
	ConsumerLeaderLeasesTbl  = "transfers.consumer_leader_leases"
	EncryptionSchema         = "transfers"
	EncryptionKeysTable      = "encryption_keys"
	DLQEntriesTable          = "transfers.dlq_entries"
	DLQArchiveTable          = "transfers.dlq_archive"
	TransferSummariesTable   = "transfers.transfer_summaries"

	SnapshotEveryTransfer = 5
	SnapshotSchemaVersion = 1
)
