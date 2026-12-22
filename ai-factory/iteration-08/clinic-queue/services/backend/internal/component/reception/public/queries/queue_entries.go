package queries

// ListQueueEntries is the published query for the current queue directory.
type ListQueueEntries struct {
	PatientID string
}

// QueueEntrySummary is the presentation view of a queue directory entry.
type QueueEntrySummary struct {
	QueueEntryID string `json:"queue_entry_id"`
	PatientID    string `json:"patient_id"`
	DisplayName  string `json:"display_name"`
	Reason       string `json:"reason"`
	Room         string `json:"room"`
	Status       string `json:"status"`
}
