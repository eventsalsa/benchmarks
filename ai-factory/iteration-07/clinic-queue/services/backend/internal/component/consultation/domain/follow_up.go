package domain

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type FollowUpStatus string

const (
	FollowUpStatusScheduled FollowUpStatus = "scheduled"
	FollowUpStatusCancelled FollowUpStatus = "cancelled"
)

// FollowUp is the state of a follow-up stream keyed by follow_up_id.
type FollowUp struct {
	FollowUpID     string
	ConsultationID string
	PatientID      string
	ScheduledFor   time.Time
	Instructions   string
	ScheduledAt    time.Time
	ReasonCode     string
	CancelledAt    time.Time
	Status         FollowUpStatus
	Scheduled      bool
	Cancelled      bool
}

func InitialFollowUp(followUpID string) FollowUp {
	return FollowUp{FollowUpID: followUpID}
}

func EvolveFollowUp(state FollowUp, event v1.Event) FollowUp {
	switch e := event.(type) {
	case v1.FollowUpScheduled:
		state.Scheduled = true
		state.Status = FollowUpStatusScheduled
		state.FollowUpID = e.FollowUpID
		state.ConsultationID = e.ConsultationID
		state.PatientID = e.PatientID
		state.ScheduledFor = e.ScheduledFor
		state.Instructions = e.Instructions
		state.ScheduledAt = e.ScheduledAt
	case v1.FollowUpCancelled:
		state.Cancelled = true
		state.Status = FollowUpStatusCancelled
		state.ReasonCode = e.ReasonCode
		state.CancelledAt = e.CancelledAt
	}
	return state
}
