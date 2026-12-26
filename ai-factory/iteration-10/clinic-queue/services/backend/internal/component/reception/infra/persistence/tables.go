package persistence

const (
	Schema                 = "reception"
	EventsTable            = "reception.events"
	StreamHeadsTable       = "reception.stream_heads"
	SnapshotsTable         = "reception.snapshots"
	ConsumerInstancesTable = "reception.consumer_instances"
	ConsumerAssignmentsTbl = "reception.consumer_assignments"
	ConsumerCheckpointsTbl = "reception.consumer_checkpoints"
	ConsumerLeaderLeasesT  = "reception.consumer_leader_leases"
	EncryptionKeysTable    = "encryption_keys"
	PoisonMessagesTable    = "reception.poison_messages"

	StreamTypePatient         = "Patient"
	StreamTypeQueueEntry      = "QueueEntry"
	StreamTypeKioskCredential = "KioskCredential" // #nosec G101 -- aggregate stream type name, not a credential
	StreamTypeFollowUp        = "FollowUp"

	KeyScopePatient         = "reception.patient"
	KeyScopeKioskCredential = "reception.kiosk_credential"
)
