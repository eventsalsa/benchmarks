package v1

import "time"

type ConsultationCompleted struct {
	ConsultationID string    `json:"consultation_id"`
	PhysicianID    string    `json:"physician_id"`
	Disposition    string    `json:"disposition"`
	CompletedAt    time.Time `json:"completed_at"`
}
