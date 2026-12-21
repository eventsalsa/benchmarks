package v1

type PatientContactUpdated struct {
	PatientID    string `json:"patient_id"`
	ContactPhone string `json:"contact_phone"`
	UpdatedAt    string `json:"updated_at"`
}

func (PatientContactUpdated) eventName() string { return "PatientContactUpdated" }
