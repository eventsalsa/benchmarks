package v1

type PatientMarkedNoShow struct {
	EntryID   string `json:"entry_id"`
	PatientID string `json:"patient_id"`
	MarkedAt  string `json:"marked_at"`
}

func (PatientMarkedNoShow) eventName() string { return "PatientMarkedNoShow" }
