package commands

import "time"

// CompleteConsultation is the published command to complete a consultation.
type CompleteConsultation struct {
	ConsultationID string
	CompletedAt    time.Time
}
