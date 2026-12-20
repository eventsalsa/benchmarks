package commands

import (
	"errors"
	"time"
)

var (
	ErrTicketNotCheckedIn = errors.New("ticket not checked in")
	ErrAlreadyTriaged     = errors.New("ticket already triaged")
	ErrInvalidTriage      = errors.New("invalid triage")
)

type AssessTriage struct {
	TicketID       string    `json:"ticket_id"`
	Priority       string    `json:"priority"`
	HeartRateBPM   int64     `json:"heart_rate_bpm"`
	TemperatureC10 int64     `json:"temperature_c10"`
	AssessedBy     string    `json:"assessed_by"`
	AssessedAt     time.Time `json:"assessed_at"`
}
