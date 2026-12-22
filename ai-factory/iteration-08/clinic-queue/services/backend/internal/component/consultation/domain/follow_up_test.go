package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinic-queue/backend/internal/component/consultation/domain"
	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

var followUpTime = time.Date(2026, 4, 6, 7, 8, 9, 0, time.UTC)

func newFollowUpSpec(t *testing.T) *spectest.Spec[domain.FollowUpState, v1.Event] {
	t.Helper()
	return spectest.For[domain.FollowUpState, v1.Event](t, domain.InitialFollowUp, domain.EvolveFollowUp)
}

func followUpScheduledEvent() v1.FollowUpScheduled {
	return v1.FollowUpScheduled{
		FollowUpID:     "fu-1",
		PatientID:      "pat-1",
		ConsultationID: "cons-1",
		Reason:         "Review lab results",
		ScheduledFor:   followUpTime.Add(48 * time.Hour),
		ScheduledAt:    followUpTime,
	}
}

func TestScheduleFollowUp(t *testing.T) {
	spec := newFollowUpSpec(t)
	cmd := domain.ScheduleFollowUp{
		FollowUpID:     "fu-1",
		PatientID:      "pat-1",
		ConsultationID: "cons-1",
		Reason:         "Review lab results",
		ScheduledFor:   followUpTime.Add(48 * time.Hour),
		ScheduledAt:    followUpTime,
	}
	spec.When("fu-1", cmd, domain.DecideScheduleFollowUp).
		Then(followUpScheduledEvent()).
		ThenState(func(state domain.FollowUpState) {
			if !state.Scheduled || state.PatientID != "pat-1" || state.Reason != "Review lab results" {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(followUpScheduledEvent()).
		When("fu-1", cmd, domain.DecideScheduleFollowUp).
		ThenNoEvents()
}
