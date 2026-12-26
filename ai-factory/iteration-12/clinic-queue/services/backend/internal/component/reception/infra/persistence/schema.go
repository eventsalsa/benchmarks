package persistence

// Schema and table names owned by the reception bounded context.
const (
	Schema = "reception"

	EventsTable              = "reception.events"
	StreamHeadsTable         = "reception.stream_heads"
	SnapshotsTable           = "reception.snapshots"
	ConsumerInstancesTable   = "reception.consumer_instances"
	ConsumerAssignmentsTable = "reception.consumer_assignments"
	ConsumerCheckpointsTable = "reception.consumer_checkpoints"
	ConsumerLeaderLeasesTbl  = "reception.consumer_leader_leases"

	PatientProfilesTable  = "reception.patient_profiles"
	QueueBoardTable       = "reception.queue_board"
	KioskCredentialsTable = "reception.kiosk_credentials"

	PatientPIIScope = "patient_pii"

	PatientSnapshotEvery         int64 = 5
	ClinicQueueSnapshotEvery     int64 = 20
	KioskCredentialSnapshotEvery int64 = 5
	SnapshotSchemaVersion              = 1
)
