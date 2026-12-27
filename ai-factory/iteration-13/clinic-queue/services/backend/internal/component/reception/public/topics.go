package public

// Cross-context integration contract topics published by reception.
const (
	TopicPatientRegistered  = "reception.integration.patient_registered.v1"
	TopicPatientErased      = "reception.integration.patient_erased.v1"
	TopicQueueEntryCalled   = "reception.integration.queue_entry_called.v1"
	TopicQueueEntryCalledV2 = "reception.integration.queue_entry_called.v2"
	TopicQueueEntryClosed   = "reception.integration.queue_entry_closed.v1"

	// BoundedContext is the canonical originating context identifier.
	BoundedContext = "reception"

	// Integration event contract type names for canonical messaging headers and AAD.
	EventTypePatientRegistered = "PatientRegistered"
	EventTypePatientErased     = "PatientErased"
	EventTypeQueueEntryCalled  = "QueueEntryCalled"
	EventTypeQueueEntryClosed  = "QueueEntryClosed"
)
