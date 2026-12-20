package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
)

const (
	minHeartRateBPM = 30
	maxHeartRateBPM = 250
	minTemperature  = 320
	maxTemperature  = 440
)

type AssessTriage struct {
	TicketID       string
	Priority       string
	HeartRateBPM   int64
	TemperatureC10 int64
	AssessedBy     string
	AssessedAt     time.Time
}

func DecideAssessTriage(state TriageTicket, cmd AssessTriage) ([]any, error) {
	if state.Status == StatusTriaged {
		return nil, ErrAlreadyTriaged
	}
	if state.Status != StatusCheckedIn {
		return nil, ErrTicketNotCheckedIn
	}

	assessedBy := strings.TrimSpace(cmd.AssessedBy)
	if !validPriority(cmd.Priority) ||
		cmd.HeartRateBPM < minHeartRateBPM || cmd.HeartRateBPM > maxHeartRateBPM ||
		cmd.TemperatureC10 < minTemperature || cmd.TemperatureC10 > maxTemperature ||
		assessedBy == "" ||
		cmd.AssessedAt.IsZero() {
		return nil, ErrInvalidTriage
	}

	return []any{eventsv1.PatientTriaged{
		TicketID:       state.TicketID,
		PatientID:      state.PatientID,
		Priority:       cmd.Priority,
		HeartRateBPM:   cmd.HeartRateBPM,
		TemperatureC10: cmd.TemperatureC10,
		AssessedBy:     assessedBy,
		AssessedAt:     cmd.AssessedAt,
	}}, nil
}
