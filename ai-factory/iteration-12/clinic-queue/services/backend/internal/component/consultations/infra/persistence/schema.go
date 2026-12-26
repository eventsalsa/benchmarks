package persistence

// Schema and table names owned by the consultations bounded context.
const (
	Schema = "consultations"

	EventsTable              = "consultations.events"
	StreamHeadsTable         = "consultations.stream_heads"
	SnapshotsTable           = "consultations.snapshots"
	ConsumerInstancesTable   = "consultations.consumer_instances"
	ConsumerAssignmentsTable = "consultations.consumer_assignments"
	ConsumerCheckpointsTable = "consultations.consumer_checkpoints"
	ConsumerLeaderLeasesTbl  = "consultations.consumer_leader_leases"

	CalledTicketsTable         = "consultations.called_tickets"
	ConsultationSummariesTable = "consultations.consultation_summaries"

	PatientPIIScope = "patient_pii"

	TicketEligibilitySnapshotEvery int64 = 5
	ConsultationSnapshotEvery      int64 = 5
	SnapshotSchemaVersion                = 1
)
