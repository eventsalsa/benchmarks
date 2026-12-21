package events

const (
	// PatientCalledV1Topic is the versioned topic for the PatientCalled integration contract.
	PatientCalledV1Topic = "reception.integration.patient_called.v1"

	// MetadataEventID carries the persisted domain event identifier on broker messages.
	MetadataEventID = "event_id"

	// MetadataTraceID carries the distributed trace identifier on broker messages.
	MetadataTraceID = "trace_id"
)
