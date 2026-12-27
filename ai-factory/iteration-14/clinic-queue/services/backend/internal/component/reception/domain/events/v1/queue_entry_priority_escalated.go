package eventsv1

import "time"

// QueueEntryPriorityEscalated is emitted when staff escalates a waiting queue entry's priority upward.
type QueueEntryPriorityEscalated struct {
	QueueEntryID     string    `json:"queue_entry_id"`
	PatientID        string    `json:"patient_id"`
	PreviousPriority string    `json:"previous_priority"`
	NewPriority      string    `json:"new_priority"`
	Reason           string    `json:"reason"`
	EscalatedBy      string    `json:"escalated_by"`
	EscalatedAt      time.Time `json:"escalated_at"`
}
