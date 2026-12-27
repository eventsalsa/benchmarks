package persistence

// Stream type names and schema-qualified tables for consultations.
const (
	StreamTypePatientRecord = "patient_record"
	StreamTypeConsultation  = "consultation"

	SchemaName = "consultations"

	EventsTable                = "consultations.events"
	StreamHeadsTable           = "consultations.stream_heads"
	SnapshotsTable             = "consultations.snapshots"
	InstancesTable             = "consultations.consumer_instances"
	AssignmentsTable           = "consultations.consumer_assignments"
	CheckpointsTable           = "consultations.consumer_checkpoints"
	LeaderLeasesTable          = "consultations.consumer_leader_leases"
	DLQEntriesTable            = "consultations.dlq_entries"
	DLQArchiveTable            = "consultations.dlq_archive"
	EncryptionKeysTable        = "encryption_keys"
	PatientProfilesTable       = "consultations.patient_profiles"
	ConsultationSummariesTable = "consultations.consultation_summaries"
	SnapshotSchemaVersion      = 2
)
