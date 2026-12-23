package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

func TestFollowUpBoundaries(t *testing.T) {
	spec := spectest.For[domain.FollowUpState, any](t, domain.InitialFollowUpState, domain.EvolveFollowUp)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	later := now.Add(24 * time.Hour)
	valid := domain.ScheduleFollowUp{
		FollowUpID:   " f1 ",
		PatientID:    " p1 ",
		ClinicianID:  " d1 ",
		ScheduledFor: later,
		ScheduledAt:  now,
	}
	scheduled := eventsv1.FollowUpScheduled{
		FollowUpID:   "f1",
		PatientID:    "p1",
		ClinicianID:  "d1",
		ScheduledFor: later,
		ScheduledAt:  now,
	}

	t.Run("rule 17 schedules follow-up", func(t *testing.T) {
		spec.When("f1", valid, domain.DecideScheduleFollowUp).
			Then(scheduled).
			ThenState(func(state domain.FollowUpState) {
				if !state.Exists || state.PatientID != "p1" || state.ClinicianID != "d1" || !state.ScheduledFor.Equal(later) {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
	})

	t.Run("rule 18 invalid follow-up refused", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.ScheduleFollowUp
		}{
			{"empty follow-up", func() domain.ScheduleFollowUp { c := valid; c.FollowUpID = " "; return c }()},
			{"empty patient", func() domain.ScheduleFollowUp { c := valid; c.PatientID = ""; return c }()},
			{"empty clinician", func() domain.ScheduleFollowUp { c := valid; c.ClinicianID = " "; return c }()},
			{"zero scheduled at", func() domain.ScheduleFollowUp { c := valid; c.ScheduledAt = time.Time{}; return c }()},
			{"zero scheduled for", func() domain.ScheduleFollowUp { c := valid; c.ScheduledFor = time.Time{}; return c }()},
			{"not after scheduled at", func() domain.ScheduleFollowUp { c := valid; c.ScheduledFor = now; return c }()},
			{"before scheduled at", func() domain.ScheduleFollowUp { c := valid; c.ScheduledFor = now.Add(-time.Hour); return c }()},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.When("f1", tc.cmd, domain.DecideScheduleFollowUp).ThenErrorIs(domain.ErrInvalidFollowUp)
			})
		}
	})

	t.Run("rule 19 duplicate follow-up refused", func(t *testing.T) {
		spec.Given(scheduled).
			When("f1", valid, domain.DecideScheduleFollowUp).
			ThenErrorIs(domain.ErrFollowUpAlreadyExists)
	})
}
