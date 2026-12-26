package v2

import (
	"time"
	"uuid"
)

// PatientCalled is emitted when reception calls a waiting patient into a room,
// evolved from frozen v1 to carry the entry's urgency priority level.
type PatientCalled struct {
	EntryID      uuid.UUID `json:"entry_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	Room         string    `json:"room"`
	TriageReason string    `json:"triage_reason"`
	Priority     string    `json:"priority"`
	CalledAt     time.Time `json:"called_at"`
}
