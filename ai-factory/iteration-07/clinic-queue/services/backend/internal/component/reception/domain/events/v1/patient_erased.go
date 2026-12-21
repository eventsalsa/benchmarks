package v1

type PatientErased struct {
	PatientID string `json:"patient_id"`
	ErasedAt  string `json:"erased_at"`
}

func (PatientErased) eventName() string { return "PatientErased" }
