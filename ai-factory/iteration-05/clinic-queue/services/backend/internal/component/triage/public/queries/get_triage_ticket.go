package queries

import (
	"errors"
	"time"
)

var ErrTicketNotFound = errors.New("triage ticket not found")

type GetTriageTicket struct {
	TicketID string
}

type TriageTicketView struct {
	TicketID       string     `json:"ticket_id"`
	PatientID      string     `json:"patient_id"`
	PatientName    string     `json:"patient_name"`
	ContactPhone   string     `json:"contact_phone"`
	ContactErased  bool       `json:"contact_erased"`
	Complaint      string     `json:"complaint"`
	CheckedInAt    time.Time  `json:"checked_in_at"`
	Status         string     `json:"status"`
	Priority       string     `json:"priority"`
	HeartRateBPM   int64      `json:"heart_rate_bpm"`
	TemperatureC10 int64      `json:"temperature_c10"`
	AssessedBy     string     `json:"assessed_by"`
	AssessedAt     *time.Time `json:"assessed_at"`
}
