package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

var queueTime = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

func newQueueSpec(t *testing.T) *spectest.Spec[domain.QueueEntryState, v1.Event] {
	t.Helper()
	return spectest.For[domain.QueueEntryState, v1.Event](t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
}

func checkedInEvent() v1.PatientCheckedIn {
	return v1.PatientCheckedIn{
		QueueEntryID: "qe-1",
		PatientID:    "pat-1",
		DisplayName:  "Ada Lovelace",
		Reason:       "Checkup",
		CheckedInAt:  queueTime,
	}
}

func TestCheckInPatient(t *testing.T) {
	spec := newQueueSpec(t)
	cmd := domain.CheckInPatient{
		QueueEntryID: "qe-1",
		PatientID:    "pat-1",
		DisplayName:  "Ada Lovelace",
		Reason:       "Checkup",
		CheckedInAt:  queueTime,
	}
	spec.When("qe-1", cmd, domain.DecideCheckInPatient).
		Then(checkedInEvent()).
		ThenState(func(state domain.QueueEntryState) {
			if !state.CheckedIn || state.PatientID != "pat-1" {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(checkedInEvent()).
		When("qe-1", cmd, domain.DecideCheckInPatient).
		ThenNoEvents()

	cancelled := v1.CheckInCancelled{QueueEntryID: "qe-1", CancelledAt: queueTime}
	spec.Given(checkedInEvent(), cancelled).
		When("qe-1", cmd, domain.DecideCheckInPatient).
		Then(checkedInEvent()).
		ThenState(func(state domain.QueueEntryState) {
			if !state.CheckedIn || state.Cancelled || state.NoShow {
				t.Fatalf("re-check-in after cancellation must reactivate queue entry: %+v", state)
			}
		})
}

func TestCallNextPatient(t *testing.T) {
	spec := newQueueSpec(t)
	cmd := domain.CallNextPatient{
		QueueEntryID: "qe-1",
		PatientID:    "pat-1",
		Room:         "Room 2",
		DisplayName:  "Ada Lovelace",
		CalledAt:     queueTime,
	}
	want := v1.PatientCalled{
		QueueEntryID: "qe-1",
		PatientID:    "pat-1",
		Room:         "Room 2",
		DisplayName:  "Ada Lovelace",
		CalledAt:     queueTime,
	}
	spec.Given(checkedInEvent()).
		When("qe-1", cmd, domain.DecideCallNextPatient).
		Then(want)

	spec.Given(checkedInEvent(), want).
		When("qe-1", cmd, domain.DecideCallNextPatient).
		ThenNoEvents()

	spec.When("qe-1", cmd, domain.DecideCallNextPatient).
		ThenErrorIs(domain.ErrQueueEntryNotFound)

	cancelled := v1.CheckInCancelled{QueueEntryID: "qe-1", CancelledAt: queueTime}
	spec.Given(checkedInEvent(), cancelled).
		When("qe-1", cmd, domain.DecideCallNextPatient).
		ThenErrorIs(domain.ErrQueueEntryNotActive)

	mismatch := domain.CallNextPatient{
		QueueEntryID: "qe-1",
		PatientID:    "pat-2",
		Room:         "Room 2",
		DisplayName:  "Other",
		CalledAt:     queueTime,
	}
	spec.Given(checkedInEvent()).
		When("qe-1", mismatch, domain.DecideCallNextPatient).
		ThenErrorIs(domain.ErrQueueEntryPatientMismatch)
}

func TestCancelCheckIn(t *testing.T) {
	spec := newQueueSpec(t)
	cmd := domain.CancelCheckIn{QueueEntryID: "qe-1", CancelledAt: queueTime}
	spec.Given(checkedInEvent()).
		When("qe-1", cmd, domain.DecideCancelCheckIn).
		Then(v1.CheckInCancelled{QueueEntryID: "qe-1", CancelledAt: queueTime})

	cancelled := v1.CheckInCancelled{QueueEntryID: "qe-1", CancelledAt: queueTime}
	spec.Given(checkedInEvent(), cancelled).
		When("qe-1", cmd, domain.DecideCancelCheckIn).
		ThenNoEvents()

	spec.When("qe-1", cmd, domain.DecideCancelCheckIn).
		ThenErrorIs(domain.ErrQueueEntryNotFound)

	noShow := v1.PatientMarkedNoShow{QueueEntryID: "qe-1", MarkedAt: queueTime}
	spec.Given(checkedInEvent(), noShow).
		When("qe-1", cmd, domain.DecideCancelCheckIn).
		ThenErrorIs(domain.ErrQueueEntryNotActive)
}

func TestMarkNoShow(t *testing.T) {
	spec := newQueueSpec(t)
	cmd := domain.MarkNoShow{QueueEntryID: "qe-1", MarkedAt: queueTime}
	spec.Given(checkedInEvent()).
		When("qe-1", cmd, domain.DecideMarkNoShow).
		Then(v1.PatientMarkedNoShow{QueueEntryID: "qe-1", MarkedAt: queueTime})

	noShow := v1.PatientMarkedNoShow{QueueEntryID: "qe-1", MarkedAt: queueTime}
	spec.Given(checkedInEvent(), noShow).
		When("qe-1", cmd, domain.DecideMarkNoShow).
		ThenNoEvents()

	spec.When("qe-1", cmd, domain.DecideMarkNoShow).
		ThenErrorIs(domain.ErrQueueEntryNotFound)

	cancelled := v1.CheckInCancelled{QueueEntryID: "qe-1", CancelledAt: queueTime}
	spec.Given(checkedInEvent(), cancelled).
		When("qe-1", cmd, domain.DecideMarkNoShow).
		ThenErrorIs(domain.ErrQueueEntryNotActive)
}
