package eventsv1

import (
	"time"
	"uuid"
)

// PatientCheckedIn records a patient entering the waiting queue.
type PatientCheckedIn struct {
	EntryID        uuid.UUID `json:"entry_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	TicketNumber   int64     `json:"ticket_number"`
	ReasonForVisit string    `json:"reason_for_visit"`
	CheckedInAt    time.Time `json:"checked_in_at"`
}
