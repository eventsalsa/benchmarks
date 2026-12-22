package queries

// GetConsultationSummary is the published query for a consultation's read-model summary.
type GetConsultationSummary struct {
	ConsultationID string
}

// ConsultationSummary is the presentation view of a consultation directory entry.
type ConsultationSummary struct {
	ConsultationID     string   `json:"consultation_id"`
	PatientID          string   `json:"patient_id"`
	Room               string   `json:"room"`
	PatientDisplayName string   `json:"patient_display_name"`
	Notes              []string `json:"notes"`
	Completed          bool     `json:"completed"`
	Erased             bool     `json:"erased"`
}
