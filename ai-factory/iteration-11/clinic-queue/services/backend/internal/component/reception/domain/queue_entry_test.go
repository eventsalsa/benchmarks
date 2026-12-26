package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func TestQueueEntrySpec(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	eid := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	pid := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	checkedIn := eventsv1.PatientCheckedIn{
		EntryID:        eid,
		PatientID:      pid,
		TicketNumber:   1,
		ReasonForVisit: "Annual checkup",
		CheckedInAt:    now,
	}
	called := eventsv1.PatientCalled{
		EntryID:   eid,
		PatientID: pid,
		Room:      "Room 1",
		CalledAt:  now.Add(time.Minute),
	}

	spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)

	t.Run("check in patient", func(t *testing.T) {
		spec.Given().
			When(eid.String(), domain.CheckInPatientCmd{
				EntryID:        eid,
				PatientID:      pid,
				TicketNumber:   1,
				ReasonForVisit: " Annual checkup ",
				CheckedInAt:    now,
			}, domain.DecideCheckInPatient).
			Then(checkedIn)
	})

	t.Run("call waiting entry", func(t *testing.T) {
		spec.Given(checkedIn).
			When(eid.String(), domain.CallNextPatientCmd{
				EntryID:  eid,
				Room:     "Room 1",
				CalledAt: now.Add(time.Minute),
			}, domain.DecideCallNextPatient).
			Then(called)
	})

	t.Run("cannot call already called entry", func(t *testing.T) {
		spec.Given(checkedIn, called).
			When(eid.String(), domain.CallNextPatientCmd{
				EntryID:  eid,
				Room:     "Room 2",
				CalledAt: now.Add(2 * time.Minute),
			}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrQueueEntryNotWaiting)
	})

	t.Run("cancel waiting entry", func(t *testing.T) {
		spec.Given(checkedIn).
			When(eid.String(), domain.CancelQueueEntryCmd{
				EntryID:     eid,
				Reason:      "patient left",
				CancelledAt: now.Add(time.Minute),
			}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{
				EntryID:     eid,
				PatientID:   pid,
				Reason:      "patient left",
				CancelledAt: now.Add(time.Minute),
			})
	})

	t.Run("no-show rejected when waiting, allowed when called", func(t *testing.T) {
		spec.Given(checkedIn).
			When(eid.String(), domain.MarkNoShowCmd{
				EntryID:  eid,
				MarkedAt: now.Add(time.Minute),
			}, domain.DecideMarkNoShow).
			ThenErrorIs(domain.ErrQueueEntryNotCalled)

		spec.Given(checkedIn, called).
			When(eid.String(), domain.MarkNoShowCmd{
				EntryID:  eid,
				MarkedAt: now.Add(2 * time.Minute),
			}, domain.DecideMarkNoShow).
			Then(eventsv1.QueueEntryMarkedNoShow{
				EntryID:   eid,
				PatientID: pid,
				MarkedAt:  now.Add(2 * time.Minute),
			})
	})

	t.Run("complete queue entry is idempotent", func(t *testing.T) {
		completed := eventsv1.QueueEntryCompleted{
			EntryID:     eid,
			PatientID:   pid,
			CompletedAt: now.Add(3 * time.Minute),
		}
		spec.Given(checkedIn, called).
			When(eid.String(), domain.CompleteQueueEntryCmd{
				EntryID:     eid,
				CompletedAt: now.Add(3 * time.Minute),
			}, domain.DecideCompleteQueueEntry).
			Then(completed)

		spec.Given(checkedIn, called, completed).
			When(eid.String(), domain.CompleteQueueEntryCmd{
				EntryID:     eid,
				CompletedAt: now.Add(4 * time.Minute),
			}, domain.DecideCompleteQueueEntry).
			ThenNoEvents()
	})
}
