package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// CallNextPatient calls the earliest waiting visit in a clinic queue into a room.
type CallNextPatient struct {
	ClinicID string
	Room     string
	CalledAt time.Time
}

// DecideCallNextPatient validates a call command and selects the FIFO queue head.
func DecideCallNextPatient(state ClinicQueue, cmd CallNextPatient) ([]any, error) {
	if strings.TrimSpace(cmd.ClinicID) == "" || strings.TrimSpace(cmd.Room) == "" {
		return nil, ErrInvalidRoom
	}
	next, ok := state.firstWaiting()
	if !ok {
		return nil, ErrQueueEmpty
	}
	return []any{eventsv1.PatientCalled{
		ClinicID:  cmd.ClinicID,
		VisitID:   next.VisitID,
		PatientID: next.PatientID,
		Room:      cmd.Room,
		CalledAt:  cmd.CalledAt,
	}}, nil
}
