package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type FollowUpState struct {
	FollowUpID   string
	PatientID    string
	ClinicianID  string
	ScheduledFor time.Time
	ScheduledAt  time.Time
	Exists       bool
}

func InitialFollowUpState(id string) FollowUpState {
	return FollowUpState{FollowUpID: id}
}

func EvolveFollowUp(state FollowUpState, event any) FollowUpState {
	if ev, ok := event.(eventsv1.FollowUpScheduled); ok {
		if state.FollowUpID == "" {
			state.FollowUpID = ev.FollowUpID
		}
		state.PatientID = ev.PatientID
		state.ClinicianID = ev.ClinicianID
		state.ScheduledFor = ev.ScheduledFor
		state.ScheduledAt = ev.ScheduledAt
		state.Exists = true
	}
	return state
}

func FoldFollowUpState(id string, events []any) FollowUpState {
	state := InitialFollowUpState(id)
	for _, ev := range events {
		state = EvolveFollowUp(state, ev)
	}
	return state
}
