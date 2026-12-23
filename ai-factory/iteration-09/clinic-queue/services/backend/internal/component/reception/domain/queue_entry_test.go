package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	eventsv2 "clinicqueue.dev/backend/internal/component/reception/domain/events/v2"
)

func TestQueueEntryBoundaries(t *testing.T) {
	spec := spectest.For[domain.QueueEntryState, any](t, domain.InitialQueueEntryState, domain.EvolveQueueEntry)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	checkedIn := eventsv1.PatientCheckedIn{
		QueueEntryID: "q1", PatientID: "p1", LocationID: "loc1", TicketNumber: 7, CheckedInAt: now,
	}

	t.Run("rule 10 check-in emits patient checked in", func(t *testing.T) {
		spec.When("q1", domain.CheckInPatient{
			QueueEntryID: "q1", PatientID: "p1", LocationID: "loc1", TicketNumber: 7, CheckedInAt: now,
		}, domain.DecideCheckIn).
			Then(checkedIn).
			ThenState(func(state domain.QueueEntryState) {
				if state.Status != domain.QueueStatusWaiting {
					t.Fatalf("status = %q", state.Status)
				}
			})
	})

	t.Run("rule 11 duplicate queue entry refused", func(t *testing.T) {
		spec.Given(checkedIn).
			When("q1", domain.CheckInPatient{QueueEntryID: "q1", PatientID: "p1", LocationID: "loc1", TicketNumber: 8, CheckedInAt: now}, domain.DecideCheckIn).
			ThenErrorIs(domain.ErrQueueEntryAlreadyExists)
	})

	t.Run("rule 12 invalid queue entry refused", func(t *testing.T) {
		base := domain.CheckInPatient{QueueEntryID: "q1", PatientID: "p1", LocationID: "loc1", TicketNumber: 1, CheckedInAt: now}
		cases := []struct {
			name string
			cmd  domain.CheckInPatient
		}{
			{"empty entry", func() domain.CheckInPatient { c := base; c.QueueEntryID = ""; return c }()},
			{"empty patient", func() domain.CheckInPatient { c := base; c.PatientID = " "; return c }()},
			{"empty location", func() domain.CheckInPatient { c := base; c.LocationID = ""; return c }()},
			{"zero ticket", func() domain.CheckInPatient { c := base; c.TicketNumber = 0; return c }()},
			{"negative ticket", func() domain.CheckInPatient { c := base; c.TicketNumber = -1; return c }()},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.When("q1", tc.cmd, domain.DecideCheckIn).ThenErrorIs(domain.ErrInvalidQueueEntry)
			})
		}
	})

	t.Run("rule 15 call transitions", func(t *testing.T) {
		spec.When("q1", domain.CallPatient{QueueEntryID: "q1", CalledAt: now}, domain.DecideCallPatient).
			ThenErrorIs(domain.ErrQueueEntryNotFound)
		spec.Given(checkedIn).
			When("q1", domain.CallPatient{QueueEntryID: "q1", CalledAt: now.Add(time.Minute)}, domain.DecideCallPatient).
			Then(eventsv2.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now.Add(time.Minute), Priority: domain.QueuePriorityRoutine}).
			ThenState(func(state domain.QueueEntryState) {
				if state.Status != domain.QueueStatusCalled || state.Priority != domain.QueuePriorityRoutine {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
		spec.Given(checkedIn).
			When("q1", domain.CallPatient{QueueEntryID: "q1", CalledAt: now, Priority: " URGENT "}, domain.DecideCallPatient).
			Then(eventsv2.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now, Priority: domain.QueuePriorityUrgent}).
			ThenState(func(state domain.QueueEntryState) {
				if state.Priority != domain.QueuePriorityUrgent {
					t.Fatalf("priority = %q", state.Priority)
				}
			})
		for _, invalid := range []string{"critical", "stat"} {
			spec.Given(checkedIn).
				When("q1", domain.CallPatient{QueueEntryID: "q1", CalledAt: now, Priority: invalid}, domain.DecideCallPatient).
				ThenErrorIs(domain.ErrInvalidQueuePriority)
		}
		spec.Given(checkedIn, eventsv1.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now}).
			When("q1", domain.CallPatient{QueueEntryID: "q1", CalledAt: now}, domain.DecideCallPatient).
			ThenErrorIs(domain.ErrQueueEntryNotWaiting)
	})

	t.Run("rule 29 historical v1 patient called folds as routine", func(t *testing.T) {
		spec.Given(checkedIn, eventsv1.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now}).
			When("q1", domain.CancelQueueEntry{QueueEntryID: "q1", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{QueueEntryID: "q1", PatientID: "p1", CancelledAt: now.Add(time.Minute)})
		spec.Given(checkedIn, eventsv1.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now}).
			When("q1", domain.MarkQueueEntryNoShow{QueueEntryID: "q1", MarkedAt: now.Add(time.Minute)}, domain.DecideMarkQueueEntryNoShow).
			ThenState(func(state domain.QueueEntryState) {
				if state.Status != domain.QueueStatusNoShow || state.Priority != domain.QueuePriorityRoutine {
					t.Fatalf("historical v1 state = %+v", state)
				}
			})
	})

	t.Run("rule 16 cancel transitions", func(t *testing.T) {
		spec.When("q1", domain.CancelQueueEntry{QueueEntryID: "q1", CancelledAt: now}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrQueueEntryNotFound)
		for _, terminal := range []any{
			eventsv1.QueueEntryCancelled{QueueEntryID: "q1", PatientID: "p1", CancelledAt: now},
			eventsv1.QueueEntryMarkedNoShow{QueueEntryID: "q1", PatientID: "p1", MarkedAt: now},
		} {
			given := []any{checkedIn, terminal}
			spec.Given(given...).
				When("q1", domain.CancelQueueEntry{QueueEntryID: "q1", CancelledAt: now}, domain.DecideCancelQueueEntry).
				ThenErrorIs(domain.ErrQueueEntryTerminal)
		}
		spec.Given(checkedIn).
			When("q1", domain.CancelQueueEntry{QueueEntryID: "q1", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{QueueEntryID: "q1", PatientID: "p1", CancelledAt: now.Add(time.Minute)}).
			ThenState(func(state domain.QueueEntryState) {
				if state.Status != domain.QueueStatusCancelled || !state.Status.Terminal() {
					t.Fatalf("status = %q", state.Status)
				}
			})
		spec.Given(checkedIn, eventsv1.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now}).
			When("q1", domain.CancelQueueEntry{QueueEntryID: "q1", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{QueueEntryID: "q1", PatientID: "p1", CancelledAt: now.Add(time.Minute)})
	})

	t.Run("rule 17 no-show transitions", func(t *testing.T) {
		spec.When("q1", domain.MarkQueueEntryNoShow{QueueEntryID: "q1", MarkedAt: now}, domain.DecideMarkQueueEntryNoShow).
			ThenErrorIs(domain.ErrQueueEntryNotFound)
		spec.Given(checkedIn).
			When("q1", domain.MarkQueueEntryNoShow{QueueEntryID: "q1", MarkedAt: now}, domain.DecideMarkQueueEntryNoShow).
			ThenErrorIs(domain.ErrQueueEntryNotCalled)
		spec.Given(checkedIn, eventsv1.PatientCalled{QueueEntryID: "q1", PatientID: "p1", CalledAt: now}).
			When("q1", domain.MarkQueueEntryNoShow{QueueEntryID: "q1", MarkedAt: now.Add(time.Minute)}, domain.DecideMarkQueueEntryNoShow).
			Then(eventsv1.QueueEntryMarkedNoShow{QueueEntryID: "q1", PatientID: "p1", MarkedAt: now.Add(time.Minute)}).
			ThenState(func(state domain.QueueEntryState) {
				if state.Status != domain.QueueStatusNoShow {
					t.Fatalf("status = %q", state.Status)
				}
			})
	})

	t.Run("rule 18 active and terminal states", func(t *testing.T) {
		if !domain.QueueStatusWaiting.Active() || !domain.QueueStatusCalled.Active() {
			t.Fatal("waiting and called must be active")
		}
		if domain.QueueStatusCancelled.Active() || domain.QueueStatusNoShow.Active() {
			t.Fatal("terminal states must not be active")
		}
		if !domain.QueueStatusCancelled.Terminal() || !domain.QueueStatusNoShow.Terminal() {
			t.Fatal("cancelled and no-show must be terminal")
		}
	})
}
