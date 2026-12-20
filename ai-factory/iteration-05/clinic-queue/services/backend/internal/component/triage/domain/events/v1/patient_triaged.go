package v1

import "time"

type PatientTriaged struct {
	TicketID       string    `json:"ticket_id"`
	PatientID      string    `json:"patient_id"`
	Priority       string    `json:"priority"`
	HeartRateBPM   int64     `json:"heart_rate_bpm"`
	TemperatureC10 int64     `json:"temperature_c10"`
	AssessedBy     string    `json:"assessed_by"`
	AssessedAt     time.Time `json:"assessed_at"`
}
