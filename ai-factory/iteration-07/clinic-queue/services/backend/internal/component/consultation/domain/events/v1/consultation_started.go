package v1

type ConsultationStarted struct {
	ConsultationID string `json:"consultation_id"`
	PatientID      string `json:"patient_id"`
	ClinicianID    string `json:"clinician_id"`
	BillingRef     string `json:"billing_ref"`
	StartedAt      string `json:"started_at"`
}

func (ConsultationStarted) eventName() string { return "ConsultationStarted" }
