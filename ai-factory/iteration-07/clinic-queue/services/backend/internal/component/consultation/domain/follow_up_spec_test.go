package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

var (
	scheduledAt   = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	scheduledFor  = time.Date(2026, 1, 8, 10, 0, 0, 0, time.UTC)
	cancelledAt   = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	earlySchedule = time.Date(2026, 1, 1, 9, 45, 0, 0, time.UTC)
)

func followUpSpec(t *testing.T) *spectest.Spec[domain.FollowUp, v1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialFollowUp, domain.EvolveFollowUp)
}

func scheduledFollowUp() v1.FollowUpScheduled {
	return v1.FollowUpScheduled{
		FollowUpID:     "f-1",
		ConsultationID: "c-1",
		PatientID:      "p-1",
		ScheduledFor:   scheduledFor,
		Instructions:   "rest and hydrate",
		ScheduledAt:    scheduledAt,
	}
}

func cancelledFollowUpEvent() v1.FollowUpCancelled {
	return v1.FollowUpCancelled{
		FollowUpID:  "f-1",
		PatientID:   "p-1",
		ReasonCode:  "patient_recovered",
		CancelledAt: cancelledAt,
	}
}

func TestFollowUpRules(t *testing.T) {
	t.Run("Rule21_schedule_requires_valid_fields_and_future_time", func(t *testing.T) {
		spec := followUpSpec(t)
		spec.When("f-1", domain.ScheduleFollowUp{
			FollowUpID: " ", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: scheduledFor, Instructions: "rest", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpSchedule)
		spec.When("f-2", domain.ScheduleFollowUp{
			FollowUpID: "f-2", ConsultationID: " ", PatientID: "p-1", ScheduledFor: scheduledFor, Instructions: "rest", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpSchedule)
		spec.When("f-3", domain.ScheduleFollowUp{
			FollowUpID: "f-3", ConsultationID: "c-1", PatientID: "", ScheduledFor: scheduledFor, Instructions: "rest", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpSchedule)
		spec.When("f-4", domain.ScheduleFollowUp{
			FollowUpID: "f-4", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: scheduledFor, Instructions: "   ", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpSchedule)
		spec.When("f-5", domain.ScheduleFollowUp{
			FollowUpID: "f-5", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: scheduledAt, Instructions: "rest", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpSchedule)
		spec.When("f-6", domain.ScheduleFollowUp{
			FollowUpID: "f-6", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: earlySchedule, Instructions: "rest", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpSchedule)
	})

	t.Run("Rule22_duplicate_schedule_matching_fields_is_noop", func(t *testing.T) {
		followUpSpec(t).Given(scheduledFollowUp()).When("f-1", domain.ScheduleFollowUp{
			FollowUpID:     " f-1 ",
			ConsultationID: " c-1 ",
			PatientID:      " p-1 ",
			ScheduledFor:   scheduledFor,
			Instructions:   " rest and hydrate ",
			ScheduledAt:    earlySchedule,
		}, domain.DecideScheduleFollowUp).ThenNoEvents()
	})

	t.Run("Rule23_duplicate_schedule_mismatched_fields_is_rejected", func(t *testing.T) {
		spec := followUpSpec(t)
		spec.Given(scheduledFollowUp()).When("f-1", domain.ScheduleFollowUp{
			FollowUpID: "f-1", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: scheduledFor, Instructions: "different", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrFollowUpAlreadyScheduled)
		spec.Given(scheduledFollowUp()).When("f-1", domain.ScheduleFollowUp{
			FollowUpID: "f-1", ConsultationID: "c-2", PatientID: "p-1", ScheduledFor: scheduledFor, Instructions: "rest and hydrate", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrFollowUpAlreadyScheduled)
		spec.Given(scheduledFollowUp()).When("f-1", domain.ScheduleFollowUp{
			FollowUpID: "f-1", ConsultationID: "c-1", PatientID: "p-2", ScheduledFor: scheduledFor, Instructions: "rest and hydrate", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrFollowUpAlreadyScheduled)
		spec.Given(scheduledFollowUp()).When("f-1", domain.ScheduleFollowUp{
			FollowUpID: "f-1", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: scheduledFor.Add(time.Hour), Instructions: "rest and hydrate", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrFollowUpAlreadyScheduled)
	})

	t.Run("Rule24_rescheduling_cancelled_follow_up_is_rejected", func(t *testing.T) {
		followUpSpec(t).Given(scheduledFollowUp(), cancelledFollowUpEvent()).When("f-1", domain.ScheduleFollowUp{
			FollowUpID: "f-1", ConsultationID: "c-1", PatientID: "p-1", ScheduledFor: scheduledFor, Instructions: "rest and hydrate", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrFollowUpCancelled)
	})

	t.Run("Rule25_schedule_emits_follow_up_scheduled", func(t *testing.T) {
		followUpSpec(t).When("f-1", domain.ScheduleFollowUp{
			FollowUpID: " f-1 ", ConsultationID: " c-1 ", PatientID: " p-1 ",
			ScheduledFor: scheduledFor, Instructions: " rest and hydrate ", ScheduledAt: scheduledAt,
		}, domain.DecideScheduleFollowUp).Then(v1.FollowUpScheduled{
			FollowUpID: "f-1", ConsultationID: "c-1", PatientID: "p-1",
			ScheduledFor: scheduledFor, Instructions: "rest and hydrate", ScheduledAt: scheduledAt,
		}).ThenState(func(state domain.FollowUp) {
			if !state.Scheduled || state.Status != domain.FollowUpStatusScheduled {
				t.Fatalf("expected scheduled state, got %+v", state)
			}
		})
	})

	t.Run("Rule26_cancelling_unknown_follow_up_is_rejected", func(t *testing.T) {
		followUpSpec(t).When("unknown", domain.CancelFollowUp{
			FollowUpID: "unknown", ReasonCode: "patient_recovered", CancelledAt: cancelledAt,
		}, domain.DecideCancelFollowUp).ThenErrorIs(domain.ErrUnknownFollowUp)
	})

	t.Run("Rule27_cancelling_cancelled_follow_up_is_noop", func(t *testing.T) {
		followUpSpec(t).Given(scheduledFollowUp(), cancelledFollowUpEvent()).When("f-1", domain.CancelFollowUp{
			FollowUpID: "f-1", ReasonCode: "another_reason", CancelledAt: cancelledAt.Add(time.Hour),
		}, domain.DecideCancelFollowUp).ThenNoEvents()
	})

	t.Run("Rule28_cancel_requires_non_empty_reason", func(t *testing.T) {
		followUpSpec(t).Given(scheduledFollowUp()).When("f-1", domain.CancelFollowUp{
			FollowUpID: "f-1", ReasonCode: "   ", CancelledAt: cancelledAt,
		}, domain.DecideCancelFollowUp).ThenErrorIs(domain.ErrInvalidFollowUpCancellation)
	})

	t.Run("Rule29_cancel_emits_follow_up_cancelled", func(t *testing.T) {
		followUpSpec(t).Given(scheduledFollowUp()).When("f-1", domain.CancelFollowUp{
			FollowUpID: "f-1", ReasonCode: " patient_recovered ", CancelledAt: cancelledAt,
		}, domain.DecideCancelFollowUp).Then(v1.FollowUpCancelled{
			FollowUpID: "f-1", PatientID: "p-1", ReasonCode: "patient_recovered", CancelledAt: cancelledAt,
		}).ThenState(func(state domain.FollowUp) {
			if !state.Cancelled || state.Status != domain.FollowUpStatusCancelled {
				t.Fatalf("expected cancelled state, got %+v", state)
			}
		})
	})
}
