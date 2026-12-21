package domain

import (
	"strings"
	"time"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type CancelFollowUp struct {
	FollowUpID  string
	ReasonCode  string
	CancelledAt time.Time
}

func DecideCancelFollowUp(state FollowUp, cmd CancelFollowUp) ([]v1.Event, error) {
	if !state.Scheduled {
		return nil, ErrUnknownFollowUp
	}
	if state.Cancelled {
		return nil, nil
	}
	reasonCode := strings.TrimSpace(cmd.ReasonCode)
	if reasonCode == "" {
		return nil, ErrInvalidFollowUpCancellation
	}
	return []v1.Event{
		v1.FollowUpCancelled{
			FollowUpID:  state.FollowUpID,
			PatientID:   state.PatientID,
			ReasonCode:  reasonCode,
			CancelledAt: cmd.CancelledAt,
		},
	}, nil
}
