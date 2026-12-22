package queries

// GetPatientSummary is the published query for a patient's read-model summary.
type GetPatientSummary struct {
	PatientID string
}

// PatientSummary is the presentation view of a patient directory entry.
type PatientSummary struct {
	PatientID   string `json:"patient_id"`
	FullName    string `json:"full_name"`
	ContactInfo string `json:"contact_info"`
	Erased      bool   `json:"erased"`
}
