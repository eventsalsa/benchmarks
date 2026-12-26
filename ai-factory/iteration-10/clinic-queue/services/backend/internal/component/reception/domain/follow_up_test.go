package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
)

func TestFollowUp(t *testing.T) {
	fid := uuid.MustParse("66666666-6666-4666-8666-666666666666")
	pid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	schedAt := time.Date(2027, 1, 10, 14, 30, 0, 0, time.UTC)

	scheduled := v1.FollowUpScheduled{
		FollowUpID:   fid,
		PatientID:    pid,
		ScheduledFor: schedAt,
		Reason:       "Post-op check",
		CreatedAt:    now,
	}
	cancelled := v1.FollowUpCancelled{
		FollowUpID:  fid,
		PatientID:   pid,
		Reason:      "rescheduled",
		CancelledAt: now,
	}

	t.Run("schedule happy path", func(t *testing.T) {
		spectest.For(t, domain.FollowUpInitial, domain.FollowUpEvolve).
			When(fid.String(), domain.ScheduleFollowUpCommand{
				FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: " Post-op check ", CreatedAt: now,
			}, domain.DecideScheduleFollowUp).
			Then(scheduled)
	})

	for _, tc := range []struct {
		name string
		cmd  domain.ScheduleFollowUpCommand
	}{
		{"nil follow up id", domain.ScheduleFollowUpCommand{PatientID: pid, ScheduledFor: schedAt, Reason: "r"}},
		{"nil patient id", domain.ScheduleFollowUpCommand{FollowUpID: fid, ScheduledFor: schedAt, Reason: "r"}},
		{"empty reason", domain.ScheduleFollowUpCommand{FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: "  "}},
		{"zero scheduled_for", domain.ScheduleFollowUpCommand{FollowUpID: fid, PatientID: pid, Reason: "r"}},
	} {
		t.Run("schedule invalid "+tc.name, func(t *testing.T) {
			spectest.For(t, domain.FollowUpInitial, domain.FollowUpEvolve).
				When(fid.String(), tc.cmd, domain.DecideScheduleFollowUp).
				ThenErrorIs(domain.ErrInvalidFollowUp)
		})
	}

	t.Run("schedule duplicate rejected", func(t *testing.T) {
		spectest.For(t, domain.FollowUpInitial, domain.FollowUpEvolve).
			Given(scheduled).
			When(fid.String(), domain.ScheduleFollowUpCommand{
				FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: "Post-op check", CreatedAt: now,
			}, domain.DecideScheduleFollowUp).
			ThenErrorIs(domain.ErrFollowUpExists)
	})

	t.Run("cancel happy path", func(t *testing.T) {
		spectest.For(t, domain.FollowUpInitial, domain.FollowUpEvolve).
			Given(scheduled).
			When(fid.String(), domain.CancelFollowUpCommand{
				FollowUpID: fid, Reason: "rescheduled", CancelledAt: now,
			}, domain.DecideCancelFollowUp).
			Then(cancelled)
	})

	t.Run("cancel unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.FollowUpInitial, domain.FollowUpEvolve).
			When(fid.String(), domain.CancelFollowUpCommand{
				FollowUpID: fid, Reason: "x", CancelledAt: now,
			}, domain.DecideCancelFollowUp).
			ThenErrorIs(domain.ErrFollowUpNotFound)
	})

	t.Run("cancel already cancelled rejected", func(t *testing.T) {
		spectest.For(t, domain.FollowUpInitial, domain.FollowUpEvolve).
			Given(scheduled, cancelled).
			When(fid.String(), domain.CancelFollowUpCommand{
				FollowUpID: fid, Reason: "x", CancelledAt: now,
			}, domain.DecideCancelFollowUp).
			ThenErrorIs(domain.ErrInvalidStateTransition)
	})
}
