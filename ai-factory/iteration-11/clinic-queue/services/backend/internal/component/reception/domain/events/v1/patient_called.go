package eventsv1

import (
	"time"
	"uuid"
)

// PatientCalled records a waiting patient being called into a consultation room.
type PatientCalled struct {
	EntryID   uuid.UUID `json:"entry_id"`
	PatientID uuid.UUID `json:"patient_id"`
	Room      string    `json:"room"`
	CalledAt  time.Time `json:"called_at"`
}
