package eventsv1

import (
	"time"
	"uuid"
)

// QueueEntryCompleted records completion of a called queue entry after consultation completes.
type QueueEntryCompleted struct {
	EntryID     uuid.UUID `json:"entry_id"`
	PatientID   uuid.UUID `json:"patient_id"`
	CompletedAt time.Time `json:"completed_at"`
}
