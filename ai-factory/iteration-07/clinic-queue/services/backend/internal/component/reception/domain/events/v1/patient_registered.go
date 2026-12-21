package v1

type PatientRegistered struct {
	PatientID    string `json:"patient_id"`
	FullName     string `json:"full_name"`
	ContactPhone string `json:"contact_phone"`
	RegisteredAt string `json:"registered_at"`
}

func (PatientRegistered) eventName() string { return "PatientRegistered" }
