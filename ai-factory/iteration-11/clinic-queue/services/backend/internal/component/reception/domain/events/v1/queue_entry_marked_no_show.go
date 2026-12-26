package eventsv1

import (
	"time"
	"uuid"
)

// QueueEntryMarkedNoShow records a called patient failing to appear.
type QueueEntryMarkedNoShow struct {
	EntryID   uuid.UUID `json:"entry_id"`
	PatientID uuid.UUID `json:"patient_id"`
	MarkedAt  time.Time `json:"marked_at"`
}
