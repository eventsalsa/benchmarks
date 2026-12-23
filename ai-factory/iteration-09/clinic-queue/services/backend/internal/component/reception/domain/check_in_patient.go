package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type CheckInPatient struct {
	QueueEntryID string
	PatientID    string
	LocationID   string
	TicketNumber int64
	CheckedInAt  time.Time
}

func ValidateCheckIn(cmd CheckInPatient) error {
	if strings.TrimSpace(cmd.QueueEntryID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" ||
		strings.TrimSpace(cmd.LocationID) == "" ||
		cmd.TicketNumber <= 0 {
		return ErrInvalidQueueEntry
	}
	return nil
}

func DecideCheckIn(state QueueEntryState, cmd CheckInPatient) ([]any, error) {
	if state.Status != QueueStatusInitial {
		return nil, ErrQueueEntryAlreadyExists
	}
	if err := ValidateCheckIn(cmd); err != nil {
		return nil, err
	}
	entryID := strings.TrimSpace(cmd.QueueEntryID)
	patientID := strings.TrimSpace(cmd.PatientID)
	locationID := strings.TrimSpace(cmd.LocationID)
	return []any{eventsv1.PatientCheckedIn{
		QueueEntryID: entryID,
		PatientID:    patientID,
		LocationID:   locationID,
		TicketNumber: cmd.TicketNumber,
		CheckedInAt:  cmd.CheckedInAt,
	}}, nil
}
