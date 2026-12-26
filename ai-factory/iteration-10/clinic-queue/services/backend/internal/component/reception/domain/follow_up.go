package domain

import (
	"strings"
	"time"
	"uuid"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// FollowUpStatus enumerates valid states of a FollowUp aggregate.
type FollowUpStatus string

const (
	FollowUpStatusNone      FollowUpStatus = ""
	FollowUpStatusScheduled FollowUpStatus = "scheduled"
	FollowUpStatusCancelled FollowUpStatus = "cancelled"
)

// FollowUpState represents the current state of a FollowUp aggregate.
type FollowUpState struct {
	FollowUpID   uuid.UUID
	PatientID    uuid.UUID
	ScheduledFor time.Time
	Reason       string
	Status       FollowUpStatus
	CancelReason string
	CreatedAt    time.Time
	CancelledAt  time.Time
}

// ScheduleFollowUpCommand schedules a follow-up for an existing non-erased patient.
type ScheduleFollowUpCommand struct {
	FollowUpID   uuid.UUID
	PatientID    uuid.UUID
	ScheduledFor time.Time
	Reason       string
	CreatedAt    time.Time
}

// CancelFollowUpCommand cancels a scheduled follow-up.
type CancelFollowUpCommand struct {
	FollowUpID  uuid.UUID
	Reason      string
	CancelledAt time.Time
}

// FollowUpInitial returns an empty initial FollowUpState.
func FollowUpInitial(_ string) FollowUpState {
	return FollowUpState{}
}

// FollowUpEvolve applies a domain event to FollowUpState.
func FollowUpEvolve(state FollowUpState, event any) FollowUpState {
	switch e := event.(type) {
	case v1.FollowUpScheduled:
		state.FollowUpID = e.FollowUpID
		state.PatientID = e.PatientID
		state.ScheduledFor = e.ScheduledFor
		state.Reason = e.Reason
		state.Status = FollowUpStatusScheduled
		state.CreatedAt = e.CreatedAt
	case v1.FollowUpCancelled:
		state.CancelReason = e.Reason
		state.Status = FollowUpStatusCancelled
		state.CancelledAt = e.CancelledAt
	}
	return state
}

// DecideScheduleFollowUp validates and emits FollowUpScheduled.
func DecideScheduleFollowUp(state FollowUpState, cmd ScheduleFollowUpCommand) ([]any, error) {
	if state.Status != FollowUpStatusNone {
		return nil, ErrFollowUpExists
	}
	reason := strings.TrimSpace(cmd.Reason)
	if cmd.FollowUpID == uuid.Nil() || cmd.PatientID == uuid.Nil() || reason == "" || cmd.ScheduledFor.IsZero() {
		return nil, ErrInvalidFollowUp
	}
	return []any{v1.FollowUpScheduled{
		FollowUpID:   cmd.FollowUpID,
		PatientID:    cmd.PatientID,
		ScheduledFor: cmd.ScheduledFor.UTC(),
		Reason:       reason,
		CreatedAt:    cmd.CreatedAt.UTC(),
	}}, nil
}

// DecideCancelFollowUp validates and emits FollowUpCancelled.
func DecideCancelFollowUp(state FollowUpState, cmd CancelFollowUpCommand) ([]any, error) {
	if state.Status == FollowUpStatusNone {
		return nil, ErrFollowUpNotFound
	}
	if state.Status != FollowUpStatusScheduled {
		return nil, ErrInvalidStateTransition
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "cancelled"
	}
	return []any{v1.FollowUpCancelled{
		FollowUpID:  state.FollowUpID,
		PatientID:   state.PatientID,
		Reason:      reason,
		CancelledAt: cmd.CancelledAt.UTC(),
	}}, nil
}
