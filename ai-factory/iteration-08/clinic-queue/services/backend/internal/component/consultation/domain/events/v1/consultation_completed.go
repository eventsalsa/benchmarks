package v1

import "time"

// ConsultationCompleted records that a consultation has ended.
type ConsultationCompleted struct {
	ConsultationID string    `json:"consultation_id"`
	CompletedAt    time.Time `json:"completed_at"`
}

func (ConsultationCompleted) isConsultationEvent() {}
