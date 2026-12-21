package v1

type ConsultationPatientErased struct {
	ConsultationID string `json:"consultation_id"`
	PatientID      string `json:"patient_id"`
	ErasedAt       string `json:"erased_at"`
}

func (ConsultationPatientErased) eventName() string { return "ConsultationPatientErased" }
