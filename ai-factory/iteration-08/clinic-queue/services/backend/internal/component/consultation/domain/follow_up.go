package domain

import (
	"time"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// FollowUpState is the folded state of the follow-up aggregate.
type FollowUpState struct {
	FollowUpID     string    `json:"follow_up_id"`
	PatientID      string    `json:"patient_id"`
	ConsultationID string    `json:"consultation_id"`
	Reason         string    `json:"reason"`
	ScheduledFor   time.Time `json:"scheduled_for"`
	ScheduledAt    time.Time `json:"scheduled_at"`
	Scheduled      bool      `json:"scheduled"`
}

// InitialFollowUp returns the empty follow-up aggregate state for a stream ID.
func InitialFollowUp(streamID string) FollowUpState {
	return FollowUpState{FollowUpID: streamID}
}

// EvolveFollowUp folds a follow-up event into the aggregate state.
func EvolveFollowUp(state FollowUpState, event v1.Event) FollowUpState {
	switch ev := event.(type) {
	case v1.FollowUpScheduled:
		state.FollowUpID = ev.FollowUpID
		state.PatientID = ev.PatientID
		state.ConsultationID = ev.ConsultationID
		state.Reason = ev.Reason
		state.ScheduledFor = ev.ScheduledFor
		state.ScheduledAt = ev.ScheduledAt
		state.Scheduled = true
	}
	return state
}

// ScheduleFollowUp schedules a follow-up for a patient after a consultation.
type ScheduleFollowUp struct {
	FollowUpID     string
	PatientID      string
	ConsultationID string
	Reason         string
	ScheduledFor   time.Time
	ScheduledAt    time.Time
}

// DecideScheduleFollowUp emits FollowUpScheduled once per follow-up stream.
func DecideScheduleFollowUp(state FollowUpState, cmd ScheduleFollowUp) ([]v1.Event, error) {
	if state.Scheduled {
		return nil, nil
	}
	return []v1.Event{
		v1.FollowUpScheduled{
			FollowUpID:     cmd.FollowUpID,
			PatientID:      cmd.PatientID,
			ConsultationID: cmd.ConsultationID,
			Reason:         cmd.Reason,
			ScheduledFor:   cmd.ScheduledFor,
			ScheduledAt:    cmd.ScheduledAt,
		},
	}, nil
}
