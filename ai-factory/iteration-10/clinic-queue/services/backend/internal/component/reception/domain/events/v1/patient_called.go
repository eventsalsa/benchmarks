package v1

import (
	"time"
	"uuid"
)

// PatientCalled is emitted when reception calls a waiting patient into a room.
type PatientCalled struct {
	EntryID      uuid.UUID `json:"entry_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	Room         string    `json:"room"`
	TriageReason string    `json:"triage_reason"`
	CalledAt     time.Time `json:"called_at"`
}
