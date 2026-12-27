package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

func TestClinicQueueRules(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue)
	strPtr := func(s string) *string { return &s }

	t.Run("Rule6_Rule7_CheckInValidation_And_KioskPriority", func(t *testing.T) {
		spec.Given().
			When("q-1", domain.CheckInPatient{
				QueueID:       "q-1",
				EntryID:       "e-1",
				PatientID:     "p-erased",
				Priority:      domain.PriorityNormal,
				CheckedInAt:   now,
				PatientActive: false,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientNotActive)

		spec.Given().
			When("q-1", domain.CheckInPatient{
				QueueID:       "q-1",
				EntryID:       "e-1",
				PatientID:     "p-1",
				Priority:      "vip",
				CheckedInAt:   now,
				PatientActive: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrInvalidCheckInRequest)

		// Kiosk cannot check in urgent or emergency priority.
		for _, p := range []string{domain.PriorityUrgent, domain.PriorityEmergency, "  URGENT  "} {
			spec.Given().
				When("q-1", domain.CheckInPatient{
					QueueID:          "q-1",
					EntryID:          "e-kiosk",
					PatientID:        "p-1",
					Priority:         p,
					CheckedInAt:      now,
					PatientActive:    true,
					InitiatedByKiosk: true,
				}, domain.DecideCheckInPatient).
				ThenErrorIs(domain.ErrKioskPriorityNotAllowed)
		}

		// Kiosk checking in normal priority succeeds.
		spec.Given().
			When("q-1", domain.CheckInPatient{
				QueueID:          "q-1",
				EntryID:          "e-kiosk-ok",
				PatientID:        "p-1",
				Priority:         domain.PriorityNormal,
				CheckedInAt:      now,
				PatientActive:    true,
				InitiatedByKiosk: true,
			}, domain.DecideCheckInPatient).
			Then(eventsv1.QueueEntryCheckedIn{
				QueueID:      "q-1",
				EntryID:      "e-kiosk-ok",
				PatientID:    "p-1",
				TicketNumber: "A-001",
				Priority:     domain.PriorityNormal,
				CheckedInAt:  now,
			})

		spec.Given(eventsv1.QueueEntryCheckedIn{
			QueueID:      "q-1",
			EntryID:      "e-1",
			PatientID:    "p-1",
			TicketNumber: "A-001",
			Priority:     domain.PriorityNormal,
			CheckedInAt:  now,
		}).
			When("q-1", domain.CheckInPatient{
				QueueID:       "q-1",
				EntryID:       "e-2",
				PatientID:     "p-1",
				Priority:      domain.PriorityUrgent,
				CheckedInAt:   now.Add(time.Minute),
				PatientActive: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientAlreadyCheckedIn)
	})

	t.Run("Rule8_MonotonicTicketNumbers_AllTiers", func(t *testing.T) {
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCancelled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Reason: "left", CancelledAt: now.Add(time.Second)},
		).
			When("q-1", domain.CheckInPatient{
				QueueID:       "q-1",
				EntryID:       "e-2",
				PatientID:     "p-2",
				Priority:      domain.PriorityNormal,
				CheckedInAt:   now.Add(2 * time.Second),
				PatientActive: true,
			}, domain.DecideCheckInPatient).
			Then(eventsv1.QueueEntryCheckedIn{
				QueueID:      "q-1",
				EntryID:      "e-2",
				PatientID:    "p-2",
				TicketNumber: "A-002",
				Priority:     domain.PriorityNormal,
				CheckedInAt:  now.Add(2 * time.Second),
			})

		spec.Given().
			When("q-1", domain.CheckInPatient{
				QueueID:       "q-1",
				EntryID:       "e-u1",
				PatientID:     "p-u1",
				Priority:      domain.PriorityUrgent,
				CheckedInAt:   now,
				PatientActive: true,
			}, domain.DecideCheckInPatient).
			Then(eventsv1.QueueEntryCheckedIn{
				QueueID:      "q-1",
				EntryID:      "e-u1",
				PatientID:    "p-u1",
				TicketNumber: "U-001",
				Priority:     domain.PriorityUrgent,
				CheckedInAt:  now,
			})

		spec.Given().
			When("q-1", domain.CheckInPatient{
				QueueID:       "q-1",
				EntryID:       "e-e1",
				PatientID:     "p-e1",
				Priority:      domain.PriorityEmergency,
				CheckedInAt:   now,
				PatientActive: true,
			}, domain.DecideCheckInPatient).
			Then(eventsv1.QueueEntryCheckedIn{
				QueueID:      "q-1",
				EntryID:      "e-e1",
				PatientID:    "p-e1",
				TicketNumber: "E-001",
				Priority:     domain.PriorityEmergency,
				CheckedInAt:  now,
			})
	})

	t.Run("Rule9_Rule10_CallNextPatient_EmergencyUrgentNormalFIFO_EmitsV2", func(t *testing.T) {
		spec.Given().
			When("q-1", domain.CallNextPatient{QueueID: "q-1", RoomCode: "   ", CalledAt: now}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrInvalidRoomCode)

		spec.Given().
			When("q-1", domain.CallNextPatient{QueueID: "q-1", RoomCode: "R-1", CalledAt: now}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrNoWaitingPatients)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-2", PatientID: "p-2", TicketNumber: "U-001", Priority: domain.PriorityUrgent, CheckedInAt: now.Add(time.Second)},
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-3", PatientID: "p-3", TicketNumber: "U-002", Priority: domain.PriorityUrgent, CheckedInAt: now.Add(2 * time.Second)},
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-4", PatientID: "p-4", TicketNumber: "E-001", Priority: domain.PriorityEmergency, CheckedInAt: now.Add(3 * time.Second)},
		).
			When("q-1", domain.CallNextPatient{QueueID: "q-1", RoomCode: "R-101", CalledAt: now.Add(4 * time.Second)}, domain.DecideCallNextPatient).
			Then(eventsv2.QueueEntryCalled{
				QueueID:      "q-1",
				EntryID:      "e-4",
				PatientID:    "p-4",
				TicketNumber: "E-001",
				RoomCode:     "R-101",
				Priority:     strPtr(domain.PriorityEmergency),
				CalledAt:     now.Add(4 * time.Second),
			})
	})

	t.Run("Rule11_EscalateQueueEntryPriority_And_PreservesTicketAndFIFO", func(t *testing.T) {
		spec.Given().
			When("q-1", domain.EscalateQueueEntryPriority{
				QueueID: "q-1", EntryID: "missing", NewPriority: domain.PriorityUrgent, Reason: "fever", EscalatedAt: now,
			}, domain.DecideEscalateQueueEntryPriority).
			ThenErrorIs(domain.ErrEntryNotFound)

		// Cannot escalate non-waiting entry.
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv2.QueueEntryCalled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", Priority: strPtr(domain.PriorityNormal), CalledAt: now.Add(time.Second)},
		).
			When("q-1", domain.EscalateQueueEntryPriority{
				QueueID: "q-1", EntryID: "e-1", NewPriority: domain.PriorityUrgent, Reason: "deteriorating", EscalatedAt: now.Add(2 * time.Second),
			}, domain.DecideEscalateQueueEntryPriority).
			ThenErrorIs(domain.ErrEntryNotWaiting)

		// Cannot escalate equal, downward, or unknown priority.
		for _, target := range []string{domain.PriorityNormal, "vip"} {
			spec.Given(
				eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			).
				When("q-1", domain.EscalateQueueEntryPriority{
					QueueID: "q-1", EntryID: "e-1", NewPriority: target, Reason: "check", EscalatedAt: now.Add(time.Second),
				}, domain.DecideEscalateQueueEntryPriority).
				ThenErrorIs(domain.ErrInvalidPriorityEscalation)
		}
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "U-001", Priority: domain.PriorityUrgent, CheckedInAt: now},
		).
			When("q-1", domain.EscalateQueueEntryPriority{
				QueueID: "q-1", EntryID: "e-1", NewPriority: domain.PriorityNormal, Reason: "mistake", EscalatedAt: now.Add(time.Second),
			}, domain.DecideEscalateQueueEntryPriority).
			ThenErrorIs(domain.ErrInvalidPriorityEscalation)

		// Blank reason rejected.
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
		).
			When("q-1", domain.EscalateQueueEntryPriority{
				QueueID: "q-1", EntryID: "e-1", NewPriority: domain.PriorityUrgent, Reason: "   ", EscalatedAt: now.Add(time.Second),
			}, domain.DecideEscalateQueueEntryPriority).
			ThenErrorIs(domain.ErrInvalidEscalationReason)

		// Valid normal -> urgent escalation emits event.
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
		).
			When("q-1", domain.EscalateQueueEntryPriority{
				QueueID: "q-1", EntryID: "e-1", NewPriority: "  URGENT ", Reason: "  high fever  ", EscalatedAt: now.Add(time.Second),
			}, domain.DecideEscalateQueueEntryPriority).
			Then(eventsv1.QueueEntryPriorityEscalated{
				QueueID:          "q-1",
				EntryID:          "e-1",
				PatientID:        "p-1",
				PreviousPriority: domain.PriorityNormal,
				NewPriority:      domain.PriorityUrgent,
				Reason:           "high fever",
				EscalatedAt:      now.Add(time.Second),
			})

		// Escalated entry keeps its original ticket_number and original check-in FIFO sequence inside the new tier.
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-2", PatientID: "p-2", TicketNumber: "U-001", Priority: domain.PriorityUrgent, CheckedInAt: now.Add(time.Second)},
			eventsv1.QueueEntryPriorityEscalated{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", PreviousPriority: domain.PriorityNormal, NewPriority: domain.PriorityUrgent, Reason: "chest discomfort", EscalatedAt: now.Add(2 * time.Second)},
		).
			When("q-1", domain.CallNextPatient{QueueID: "q-1", RoomCode: "R-2", CalledAt: now.Add(3 * time.Second)}, domain.DecideCallNextPatient).
			Then(eventsv2.QueueEntryCalled{
				QueueID:      "q-1",
				EntryID:      "e-1",
				PatientID:    "p-1",
				TicketNumber: "A-001",
				RoomCode:     "R-2",
				Priority:     strPtr(domain.PriorityUrgent),
				CalledAt:     now.Add(3 * time.Second),
			})
	})

	t.Run("Rule12_CancelQueueEntry", func(t *testing.T) {
		spec.Given().
			When("q-1", domain.CancelQueueEntry{QueueID: "q-1", EntryID: "missing", CancelledAt: now}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrEntryNotFound)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCancelled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Reason: "cancelled", CancelledAt: now.Add(time.Second)},
		).
			When("q-1", domain.CancelQueueEntry{QueueID: "q-1", EntryID: "e-1", CancelledAt: now.Add(2 * time.Second)}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrEntryCannotBeCancelled)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCalled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", CalledAt: now.Add(time.Second)},
		).
			When("q-1", domain.CancelQueueEntry{QueueID: "q-1", EntryID: "e-1", Reason: "patient_left", CancelledAt: now.Add(2 * time.Second)}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{
				QueueID:      "q-1",
				EntryID:      "e-1",
				PatientID:    "p-1",
				TicketNumber: "A-001",
				Reason:       "patient_left",
				CancelledAt:  now.Add(2 * time.Second),
			})
	})

	t.Run("Rule13_RecordNoShow", func(t *testing.T) {
		spec.Given().
			When("q-1", domain.RecordNoShow{QueueID: "q-1", EntryID: "missing", MarkedAt: now}, domain.DecideRecordNoShow).
			ThenErrorIs(domain.ErrEntryNotFound)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
		).
			When("q-1", domain.RecordNoShow{QueueID: "q-1", EntryID: "e-1", MarkedAt: now.Add(time.Second)}, domain.DecideRecordNoShow).
			ThenErrorIs(domain.ErrEntryNotCalled)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCalled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", CalledAt: now.Add(time.Second)},
		).
			When("q-1", domain.RecordNoShow{QueueID: "q-1", EntryID: "e-1", MarkedAt: now.Add(2 * time.Second)}, domain.DecideRecordNoShow).
			Then(eventsv1.QueueEntryMarkedNoShow{
				QueueID:      "q-1",
				EntryID:      "e-1",
				PatientID:    "p-1",
				TicketNumber: "A-001",
				MarkedAt:     now.Add(2 * time.Second),
			})
	})

	t.Run("Rule14_CompleteQueueEntry_V2_ReferralAndIdempotent", func(t *testing.T) {
		spec.Given().
			When("q-1", domain.CompleteQueueEntry{QueueID: "q-1", EntryID: "missing", CompletedAt: now}, domain.DecideCompleteQueueEntry).
			ThenErrorIs(domain.ErrEntryNotFound)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
		).
			When("q-1", domain.CompleteQueueEntry{QueueID: "q-1", EntryID: "e-1", CompletedAt: now.Add(time.Second)}, domain.DecideCompleteQueueEntry).
			ThenErrorIs(domain.ErrEntryNotCalled)

		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCalled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", CalledAt: now.Add(time.Second)},
		).
			When("q-1", domain.CompleteQueueEntry{
				QueueID:           "q-1",
				EntryID:           "e-1",
				ReferralRequested: true,
				ReferralSpecialty: strPtr("  Cardiology "),
				CompletedAt:       now.Add(2 * time.Second),
			}, domain.DecideCompleteQueueEntry).
			Then(eventsv2.QueueEntryCompleted{
				QueueID:           "q-1",
				EntryID:           "e-1",
				PatientID:         "p-1",
				TicketNumber:      "A-001",
				ReferralRequested: true,
				ReferralSpecialty: strPtr("cardiology"),
				CompletedAt:       now.Add(2 * time.Second),
			})

		// Idempotent replay with historical v1 QueueEntryCompleted.
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv1.QueueEntryCalled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", CalledAt: now.Add(time.Second)},
			eventsv1.QueueEntryCompleted{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", CompletedAt: now.Add(2 * time.Second)},
		).
			When("q-1", domain.CompleteQueueEntry{QueueID: "q-1", EntryID: "e-1", CompletedAt: now.Add(3 * time.Second)}, domain.DecideCompleteQueueEntry).
			ThenNoEvents()

		// Idempotent replay with v2 QueueEntryCompleted.
		spec.Given(
			eventsv1.QueueEntryCheckedIn{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", Priority: domain.PriorityNormal, CheckedInAt: now},
			eventsv2.QueueEntryCalled{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", Priority: strPtr(domain.PriorityNormal), CalledAt: now.Add(time.Second)},
			eventsv2.QueueEntryCompleted{QueueID: "q-1", EntryID: "e-1", PatientID: "p-1", TicketNumber: "A-001", ReferralRequested: true, ReferralSpecialty: strPtr("cardiology"), CompletedAt: now.Add(2 * time.Second)},
		).
			When("q-1", domain.CompleteQueueEntry{QueueID: "q-1", EntryID: "e-1", CompletedAt: now.Add(3 * time.Second)}, domain.DecideCompleteQueueEntry).
			ThenNoEvents()
	})
}
