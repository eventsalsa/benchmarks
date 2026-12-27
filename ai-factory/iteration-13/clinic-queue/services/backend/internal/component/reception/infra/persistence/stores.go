package persistence

// Stream type names for reception aggregates.
const (
	StreamTypePatient         = "patient"
	StreamTypeClinicQueue     = "clinic_queue"
	StreamTypeKioskCredential = "kiosk_credential" // #nosec G101 -- stream type identifier, not a credential

	SchemaName = "reception"

	EventsTable           = "reception.events"
	StreamHeadsTable      = "reception.stream_heads"
	SnapshotsTable        = "reception.snapshots"
	InstancesTable        = "reception.consumer_instances"
	AssignmentsTable      = "reception.consumer_assignments"
	CheckpointsTable      = "reception.consumer_checkpoints"
	LeaderLeasesTable     = "reception.consumer_leader_leases"
	DLQEntriesTable       = "reception.dlq_entries"
	DLQArchiveTable       = "reception.dlq_archive"
	EncryptionKeysTable   = "encryption_keys"
	PatientDirectoryTable = "reception.patient_directory"
	QueueBoardTable       = "reception.queue_board"
	KioskCredentialsTable = "reception.kiosk_credentials"
	DefaultQueueID        = "default"
	SnapshotSchemaVersion = 2
)
