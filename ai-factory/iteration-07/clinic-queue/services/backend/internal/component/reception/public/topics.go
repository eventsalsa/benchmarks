package public

// Versioned reception integration contract identifiers and broker topics.
const (
	ContractPatientCalled = "reception.integration.patient_called.v1"
	ContractPatientErased = "reception.integration.patient_erased.v1"

	TopicPatientCalled = ContractPatientCalled
	TopicPatientErased = ContractPatientErased
)
