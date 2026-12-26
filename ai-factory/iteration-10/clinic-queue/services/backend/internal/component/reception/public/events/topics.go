package events

const (
	// TopicPatientCalledV1 is the NATS JetStream topic for PatientCalledV1 contracts.
	TopicPatientCalledV1 = "reception.integration.patient_called.v1"
	// TopicPatientErasedV1 is the NATS JetStream topic for PatientErasedV1 contracts.
	TopicPatientErasedV1 = "reception.integration.patient_erased.v1"
	// AlgorithmAES256GCM is the allowed cipher identifier for SealedPayload.
	AlgorithmAES256GCM = "aes-256-gcm"
	// BoundedContext is the canonical producer bounded-context name.
	BoundedContext = "reception"
)
