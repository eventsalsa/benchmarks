package domain

import (
	"strings"
	"time"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type ScheduleFollowUp struct {
	FollowUpID     string
	ConsultationID string
	PatientID      string
	ScheduledFor   time.Time
	Instructions   string
	ScheduledAt    time.Time
}

func DecideScheduleFollowUp(state FollowUp, cmd ScheduleFollowUp) ([]v1.Event, error) {
	followUpID := strings.TrimSpace(cmd.FollowUpID)
	consultationID := strings.TrimSpace(cmd.ConsultationID)
	patientID := strings.TrimSpace(cmd.PatientID)
	instructions := strings.TrimSpace(cmd.Instructions)
	if followUpID == "" || consultationID == "" || patientID == "" || instructions == "" || !cmd.ScheduledFor.After(cmd.ScheduledAt) {
		return nil, ErrInvalidFollowUpSchedule
	}
	if state.Cancelled {
		return nil, ErrFollowUpCancelled
	}
	if state.Scheduled {
		if state.ConsultationID == consultationID &&
			state.PatientID == patientID &&
			state.ScheduledFor.Equal(cmd.ScheduledFor) &&
			state.Instructions == instructions {
			return nil, nil
		}
		return nil, ErrFollowUpAlreadyScheduled
	}
	return []v1.Event{
		v1.FollowUpScheduled{
			FollowUpID:     followUpID,
			ConsultationID: consultationID,
			PatientID:      patientID,
			ScheduledFor:   cmd.ScheduledFor,
			Instructions:   instructions,
			ScheduledAt:    cmd.ScheduledAt,
		},
	}, nil
}
