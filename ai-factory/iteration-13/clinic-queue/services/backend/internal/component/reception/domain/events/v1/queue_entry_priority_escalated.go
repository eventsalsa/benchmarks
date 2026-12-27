package v1

import "time"

// QueueEntryPriorityEscalated is emitted when a waiting queue entry's priority is escalated upward.
type QueueEntryPriorityEscalated struct {
	QueueID          string    `json:"queue_id"`
	EntryID          string    `json:"entry_id"`
	PatientID        string    `json:"patient_id"`
	PreviousPriority string    `json:"previous_priority"`
	NewPriority      string    `json:"new_priority"`
	Reason           string    `json:"reason"`
	EscalatedAt      time.Time `json:"escalated_at"`
}
