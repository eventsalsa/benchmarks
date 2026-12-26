package persistence

const (
	Schema                 = "consultation"
	EventsTable            = "consultation.events"
	StreamHeadsTable       = "consultation.stream_heads"
	SnapshotsTable         = "consultation.snapshots"
	ConsumerInstancesTable = "consultation.consumer_instances"
	ConsumerAssignmentsTbl = "consultation.consumer_assignments"
	ConsumerCheckpointsTbl = "consultation.consumer_checkpoints"
	ConsumerLeaderLeasesT  = "consultation.consumer_leader_leases"
	EncryptionKeysTable    = "encryption_keys"
	PoisonMessagesTable    = "consultation.poison_messages"

	StreamTypeConsultation = "Consultation"

	KeyScopePatient = "consultation.patient"
)
