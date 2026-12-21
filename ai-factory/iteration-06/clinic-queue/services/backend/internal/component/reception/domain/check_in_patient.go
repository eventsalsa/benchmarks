package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// CheckInPatient adds a registered patient visit to a clinic waiting queue.
type CheckInPatient struct {
	ClinicID    string
	VisitID     string
	PatientID   string
	CheckedInAt time.Time
}

// DecideCheckInPatient validates a check-in command against the clinic queue state.
// Re-checking an already waiting or already called visit is an idempotent no-op.
func DecideCheckInPatient(state ClinicQueue, cmd CheckInPatient) ([]any, error) {
	if strings.TrimSpace(cmd.ClinicID) == "" ||
		strings.TrimSpace(cmd.VisitID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" {
		return nil, ErrInvalidCheckIn
	}
	if entry, exists := state.findEntry(cmd.VisitID); exists &&
		(entry.Status == QueueStatusWaiting || entry.Status == QueueStatusCalled) {
		return nil, nil
	}
	return []any{eventsv1.PatientCheckedIn{
		ClinicID:    cmd.ClinicID,
		VisitID:     cmd.VisitID,
		PatientID:   cmd.PatientID,
		CheckedInAt: cmd.CheckedInAt,
	}}, nil
}
