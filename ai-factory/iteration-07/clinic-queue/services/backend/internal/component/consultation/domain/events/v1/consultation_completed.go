package v1

type ConsultationCompleted struct {
	ConsultationID string `json:"consultation_id"`
	PatientID      string `json:"patient_id"`
	Outcome        string `json:"outcome"`
	CompletedAt    string `json:"completed_at"`
}

func (ConsultationCompleted) eventName() string { return "ConsultationCompleted" }
