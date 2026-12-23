package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type ScheduleFollowUp struct {
	FollowUpID   string
	PatientID    string
	ClinicianID  string
	ScheduledFor time.Time
	ScheduledAt  time.Time
}

func ValidateScheduleFollowUp(cmd ScheduleFollowUp) error {
	if strings.TrimSpace(cmd.FollowUpID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" ||
		strings.TrimSpace(cmd.ClinicianID) == "" ||
		cmd.ScheduledAt.IsZero() ||
		cmd.ScheduledFor.IsZero() ||
		!cmd.ScheduledFor.After(cmd.ScheduledAt) {
		return ErrInvalidFollowUp
	}
	return nil
}

func DecideScheduleFollowUp(state FollowUpState, cmd ScheduleFollowUp) ([]any, error) {
	if state.Exists {
		return nil, ErrFollowUpAlreadyExists
	}
	if err := ValidateScheduleFollowUp(cmd); err != nil {
		return nil, err
	}
	return []any{eventsv1.FollowUpScheduled{
		FollowUpID:   strings.TrimSpace(cmd.FollowUpID),
		PatientID:    strings.TrimSpace(cmd.PatientID),
		ClinicianID:  strings.TrimSpace(cmd.ClinicianID),
		ScheduledFor: cmd.ScheduledFor,
		ScheduledAt:  cmd.ScheduledAt,
	}}, nil
}
