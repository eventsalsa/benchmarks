package v1

import "time"

type ConsultationHandedOver struct {
	ConsultationID  string    `json:"consultation_id"`
	FromPhysicianID string    `json:"from_physician_id"`
	ToPhysicianID   string    `json:"to_physician_id"`
	Reason          string    `json:"reason"`
	HandedOverAt    time.Time `json:"handed_over_at"`
}
