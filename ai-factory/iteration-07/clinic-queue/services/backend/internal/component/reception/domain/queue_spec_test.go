package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func queueSpec(t *testing.T) *spectest.Spec[domain.QueueEntry, v1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
}

func checkedInEntry() v1.PatientCheckedIn {
	return v1.PatientCheckedIn{
		EntryID:     "e-1",
		PatientID:   "p-1",
		Priority:    domain.PriorityStandard,
		VisitReason: "checkup",
		CheckedInAt: "2026-01-01T10:00:00Z",
	}
}

func TestQueueEntryLifecycleRules(t *testing.T) {
	checkedInAt := "2026-01-01T10:00:00Z"
	calledAt := "2026-01-01T10:05:00Z"
	cancelledAt := "2026-01-01T10:06:00Z"
	markedAt := "2026-01-01T10:07:00Z"

	t.Run("Rule13_checkin_requires_non_empty_identifiers", func(t *testing.T) {
		spec := queueSpec(t)
		spec.When("e-1", domain.CheckInPatient{EntryID: "", PatientID: "p-1", Priority: "standard", CheckedInAt: checkedInAt}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrInvalidQueueEntry)
		spec.When("e-1", domain.CheckInPatient{EntryID: "e-1", PatientID: "  ", Priority: "standard", CheckedInAt: checkedInAt}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrInvalidQueueEntry)
	})

	t.Run("Rule14_checkin_requires_valid_priority", func(t *testing.T) {
		spec := queueSpec(t)
		spec.When("e-1", domain.CheckInPatient{EntryID: "e-1", PatientID: "p-1", Priority: "critical", CheckedInAt: checkedInAt}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrInvalidPriority)
		spec.When("e-1", domain.CheckInPatient{EntryID: " e-1 ", PatientID: " p-1 ", Priority: " urgent ", VisitReason: " fever ", CheckedInAt: checkedInAt}, domain.DecideCheckInPatient).
			Then(v1.PatientCheckedIn{EntryID: "e-1", PatientID: "p-1", Priority: "urgent", VisitReason: "fever", CheckedInAt: checkedInAt})
		spec.When("e-2", domain.CheckInPatient{EntryID: "e-2", PatientID: "p-1", Priority: "standard", CheckedInAt: checkedInAt}, domain.DecideCheckInPatient).
			Then(v1.PatientCheckedIn{EntryID: "e-2", PatientID: "p-1", Priority: "standard", CheckedInAt: checkedInAt})
	})

	t.Run("Rule15_matching_duplicate_checkin_is_noop", func(t *testing.T) {
		queueSpec(t).Given(checkedInEntry()).When("e-1", domain.CheckInPatient{
			EntryID:     "e-1",
			PatientID:   "p-1",
			Priority:    "standard",
			VisitReason: "checkup",
			CheckedInAt: checkedInAt,
		}, domain.DecideCheckInPatient).ThenNoEvents()
	})

	t.Run("Rule16_mismatched_checkin_on_checked_in_entry_rejected", func(t *testing.T) {
		spec := queueSpec(t)
		spec.Given(checkedInEntry()).When("e-1", domain.CheckInPatient{
			EntryID:     "e-1",
			PatientID:   "p-2",
			Priority:    "standard",
			VisitReason: "checkup",
			CheckedInAt: checkedInAt,
		}, domain.DecideCheckInPatient).ThenErrorIs(domain.ErrQueueEntryAlreadyCheckedIn)
		spec.Given(checkedInEntry()).When("e-1", domain.CheckInPatient{
			EntryID:     "e-1",
			PatientID:   "p-1",
			Priority:    "urgent",
			VisitReason: "checkup",
			CheckedInAt: checkedInAt,
		}, domain.DecideCheckInPatient).ThenErrorIs(domain.ErrQueueEntryAlreadyCheckedIn)
		spec.Given(checkedInEntry()).When("e-1", domain.CheckInPatient{
			EntryID:     "e-1",
			PatientID:   "p-1",
			Priority:    "standard",
			VisitReason: "different",
			CheckedInAt: checkedInAt,
		}, domain.DecideCheckInPatient).ThenErrorIs(domain.ErrQueueEntryAlreadyCheckedIn)
	})

	t.Run("Rule17_call_requires_known_entry_and_room", func(t *testing.T) {
		spec := queueSpec(t)
		spec.When("unknown", domain.CallNextPatient{EntryID: "unknown", Room: "R1", CalledAt: calledAt}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrUnknownQueueEntry)
		spec.Given(checkedInEntry()).When("e-1", domain.CallNextPatient{EntryID: "e-1", Room: "  ", CalledAt: calledAt}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrInvalidRoom)
		spec.Given(checkedInEntry()).When("e-1", domain.CallNextPatient{EntryID: "e-1", Room: " R1 ", CalledAt: calledAt}, domain.DecideCallNextPatient).
			Then(v1.PatientCalled{EntryID: "e-1", PatientID: "p-1", Room: "R1", CalledAt: calledAt})
	})

	t.Run("Rule18_calling_called_entry_is_noop", func(t *testing.T) {
		queueSpec(t).Given(checkedInEntry(), v1.PatientCalled{EntryID: "e-1", PatientID: "p-1", Room: "R1", CalledAt: calledAt}).
			When("e-1", domain.CallNextPatient{EntryID: "e-1", Room: "R2", CalledAt: markedAt}, domain.DecideCallNextPatient).
			ThenNoEvents()
	})

	t.Run("Rule19_calling_cancelled_or_no_show_rejected", func(t *testing.T) {
		spec := queueSpec(t)
		spec.Given(checkedInEntry(), v1.QueueEntryCancelled{EntryID: "e-1", PatientID: "p-1", ReasonCode: "left", CancelledAt: cancelledAt}).
			When("e-1", domain.CallNextPatient{EntryID: "e-1", Room: "R1", CalledAt: calledAt}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrQueueEntryCancelled)
		spec.Given(checkedInEntry(), v1.PatientMarkedNoShow{EntryID: "e-1", PatientID: "p-1", MarkedAt: markedAt}).
			When("e-1", domain.CallNextPatient{EntryID: "e-1", Room: "R1", CalledAt: calledAt}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrQueueEntryNoShow)
	})

	t.Run("Rule20_cancel_requires_known_entry_and_reason", func(t *testing.T) {
		spec := queueSpec(t)
		spec.When("unknown", domain.CancelQueueEntry{EntryID: "unknown", ReasonCode: "left", CancelledAt: cancelledAt}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrUnknownQueueEntry)
		spec.Given(checkedInEntry()).When("e-1", domain.CancelQueueEntry{EntryID: "e-1", ReasonCode: " ", CancelledAt: cancelledAt}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrInvalidCancelReason)
		spec.Given(checkedInEntry()).When("e-1", domain.CancelQueueEntry{EntryID: "e-1", ReasonCode: " left ", CancelledAt: cancelledAt}, domain.DecideCancelQueueEntry).
			Then(v1.QueueEntryCancelled{EntryID: "e-1", PatientID: "p-1", ReasonCode: "left", CancelledAt: cancelledAt})
	})

	t.Run("Rule21_cancelling_cancelled_entry_is_noop", func(t *testing.T) {
		queueSpec(t).Given(checkedInEntry(), v1.QueueEntryCancelled{EntryID: "e-1", PatientID: "p-1", ReasonCode: "left", CancelledAt: cancelledAt}).
			When("e-1", domain.CancelQueueEntry{EntryID: "e-1", ReasonCode: "duplicate", CancelledAt: markedAt}, domain.DecideCancelQueueEntry).
			ThenNoEvents()
	})

	t.Run("Rule22_cancelling_called_or_no_show_rejected", func(t *testing.T) {
		spec := queueSpec(t)
		spec.Given(checkedInEntry(), v1.PatientCalled{EntryID: "e-1", PatientID: "p-1", Room: "R1", CalledAt: calledAt}).
			When("e-1", domain.CancelQueueEntry{EntryID: "e-1", ReasonCode: "left", CancelledAt: cancelledAt}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrQueueEntryCalled)
		spec.Given(checkedInEntry(), v1.PatientMarkedNoShow{EntryID: "e-1", PatientID: "p-1", MarkedAt: markedAt}).
			When("e-1", domain.CancelQueueEntry{EntryID: "e-1", ReasonCode: "left", CancelledAt: cancelledAt}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrQueueEntryNoShow)
	})

	t.Run("Rule23_mark_no_show_requires_known_entry", func(t *testing.T) {
		spec := queueSpec(t)
		spec.When("unknown", domain.MarkNoShow{EntryID: "unknown", MarkedAt: markedAt}, domain.DecideMarkNoShow).
			ThenErrorIs(domain.ErrUnknownQueueEntry)
		spec.Given(checkedInEntry()).When("e-1", domain.MarkNoShow{EntryID: "e-1", MarkedAt: markedAt}, domain.DecideMarkNoShow).
			Then(v1.PatientMarkedNoShow{EntryID: "e-1", PatientID: "p-1", MarkedAt: markedAt})
	})

	t.Run("Rule24_marking_no_show_twice_is_noop", func(t *testing.T) {
		queueSpec(t).Given(checkedInEntry(), v1.PatientMarkedNoShow{EntryID: "e-1", PatientID: "p-1", MarkedAt: markedAt}).
			When("e-1", domain.MarkNoShow{EntryID: "e-1", MarkedAt: calledAt}, domain.DecideMarkNoShow).
			ThenNoEvents()
	})

	t.Run("Rule25_marking_cancelled_or_called_no_show_rejected", func(t *testing.T) {
		spec := queueSpec(t)
		spec.Given(checkedInEntry(), v1.QueueEntryCancelled{EntryID: "e-1", PatientID: "p-1", ReasonCode: "left", CancelledAt: cancelledAt}).
			When("e-1", domain.MarkNoShow{EntryID: "e-1", MarkedAt: markedAt}, domain.DecideMarkNoShow).
			ThenErrorIs(domain.ErrQueueEntryCancelled)
		spec.Given(checkedInEntry(), v1.PatientCalled{EntryID: "e-1", PatientID: "p-1", Room: "R1", CalledAt: calledAt}).
			When("e-1", domain.MarkNoShow{EntryID: "e-1", MarkedAt: markedAt}, domain.DecideMarkNoShow).
			ThenErrorIs(domain.ErrQueueEntryCalled)
	})
}
