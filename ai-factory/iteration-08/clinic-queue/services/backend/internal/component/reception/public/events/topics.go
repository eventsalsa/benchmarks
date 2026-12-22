package events

// Versioned Watermill topic names and topic-independent AAD contract identities.
const (
	TopicPatientCalledV1 = "reception.integration.patient_called.v1"
	TopicPatientErasedV1 = "reception.integration.patient_erased.v1"

	ContractTypePatientCalledV1 = "clinic.reception.v1.PatientCalledV1"
	ContractTypePatientErasedV1 = "clinic.reception.v1.PatientErasedV1"

	ProducerBC = "reception"

	// SealedPayloadAlgorithmAES256GCM is the only algorithm accepted by receivers.
	SealedPayloadAlgorithmAES256GCM = "aes-256-gcm"
)
