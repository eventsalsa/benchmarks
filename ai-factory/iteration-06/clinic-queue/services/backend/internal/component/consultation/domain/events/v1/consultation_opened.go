package v1

import "time"

// ConsultationOpened records that a consultation room visit was opened.
type ConsultationOpened struct {
	ConsultationID string    `json:"consultation_id"`
	VisitID        string    `json:"visit_id"`
	PatientID      string    `json:"patient_id"`
	ClinicID       string    `json:"clinic_id"`
	Room           string    `json:"room"`
	OpenedAt       time.Time `json:"opened_at"`
}
