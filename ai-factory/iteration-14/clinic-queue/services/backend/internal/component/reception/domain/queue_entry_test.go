package domain_test

import (
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

func TestQueueEntryRules(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.Run("rule 6: valid priorities normal, standard, urgent, emergency accepted", func(t *testing.T) {
		t.Parallel()
		for _, prio := range []string{"normal", "standard", "urgent", "emergency"} {
			t.Run(prio, func(t *testing.T) {
				t.Parallel()
				spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
				spec.Given().
					When("q-1", domain.CheckInPatient{
						QueueEntryID:  "q-1",
						PatientID:     "p-1",
						QueueNumber:   1,
						Priority:      prio,
						CheckedInAt:   now,
						PatientExists: true,
					}, domain.DecideCheckInPatient).
					Then(eventsv1.PatientCheckedIn{
						QueueEntryID: "q-1",
						PatientID:    "p-1",
						ClinicDay:    "2026-12-27",
						QueueNumber:  1,
						Priority:     prio,
						CheckedInAt:  now,
					})
			})
		}
	})

	t.Run("rule 6: missing or erased patient rejected", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name   string
			exists bool
			erased bool
		}{
			{"missing", false, false},
			{"erased", true, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
				spec.Given().
					When("q-1", domain.CheckInPatient{
						QueueEntryID:  "q-1",
						PatientID:     "p-1",
						QueueNumber:   1,
						Priority:      "normal",
						CheckedInAt:   now,
						PatientExists: tc.exists,
						PatientErased: tc.erased,
					}, domain.DecideCheckInPatient).
					ThenErrorIs(domain.ErrPatientNotFoundOrErased)
			})
		}
	})

	t.Run("rule 6: invalid priority rejected", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		spec.Given().
			When("q-1", domain.CheckInPatient{
				QueueEntryID:  "q-1",
				PatientID:     "p-1",
				QueueNumber:   1,
				Priority:      "vip",
				CheckedInAt:   now,
				PatientExists: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrInvalidQueuePriority)
	})

	t.Run("rule 6: duplicate active check-in rejected", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		spec.Given().
			When("q-2", domain.CheckInPatient{
				QueueEntryID:     "q-2",
				PatientID:        "p-1",
				QueueNumber:      2,
				Priority:         "normal",
				CheckedInAt:      now,
				PatientExists:    true,
				HasActiveInQueue: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientAlreadyActiveInQueue)
	})

	t.Run("rule 7: kiosk may only check in normal or legacy standard priority", func(t *testing.T) {
		t.Parallel()
		for _, allowed := range []string{"normal", "standard"} {
			spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
			spec.Given().
				When("q-1", domain.CheckInPatient{
					QueueEntryID:  "q-1",
					PatientID:     "p-1",
					QueueNumber:   1,
					Priority:      allowed,
					CheckedInAt:   now,
					PatientExists: true,
					IsKiosk:       true,
				}, domain.DecideCheckInPatient).
				Then(eventsv1.PatientCheckedIn{
					QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: allowed, CheckedInAt: now,
				})
		}
		for _, denied := range []string{"urgent", "emergency"} {
			spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
			spec.Given().
				When("q-1", domain.CheckInPatient{
					QueueEntryID:  "q-1",
					PatientID:     "p-1",
					QueueNumber:   1,
					Priority:      denied,
					CheckedInAt:   now,
					PatientExists: true,
					IsKiosk:       true,
				}, domain.DecideCheckInPatient).
				ThenErrorIs(domain.ErrKioskNormalPriorityOnly)
		}
	})

	t.Run("rule 8: escalation upward-only with valid reason on waiting entry", func(t *testing.T) {
		t.Parallel()
		// normal -> urgent -> emergency
		spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		spec.Given(eventsv1.PatientCheckedIn{
			QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "normal", CheckedInAt: now,
		}).When("q-1", domain.EscalateQueueEntryPriority{
			QueueEntryID: "q-1", NewPriority: "urgent", Reason: "Worsening fever", EscalatedBy: "rec-1", EscalatedAt: now.Add(time.Minute),
		}, domain.DecideEscalateQueueEntryPriority).
			Then(eventsv1.QueueEntryPriorityEscalated{
				QueueEntryID: "q-1", PatientID: "p-1", PreviousPriority: "normal", NewPriority: "urgent",
				Reason: "Worsening fever", EscalatedBy: "rec-1", EscalatedAt: now.Add(time.Minute),
			})

		// legacy standard -> emergency
		specStd := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specStd.Given(eventsv1.PatientCheckedIn{
			QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now,
		}).When("q-1", domain.EscalateQueueEntryPriority{
			QueueEntryID: "q-1", NewPriority: "emergency", Reason: "Chest pain", EscalatedBy: "dr-1", EscalatedAt: now.Add(time.Minute),
		}, domain.DecideEscalateQueueEntryPriority).
			Then(eventsv1.QueueEntryPriorityEscalated{
				QueueEntryID: "q-1", PatientID: "p-1", PreviousPriority: "standard", NewPriority: "emergency",
				Reason: "Chest pain", EscalatedBy: "dr-1", EscalatedAt: now.Add(time.Minute),
			})

		// non-waiting rejected
		specCalled := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specCalled.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "normal", CheckedInAt: now},
			eventsv2.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute), Priority: "normal"},
		).When("q-1", domain.EscalateQueueEntryPriority{
			QueueEntryID: "q-1", NewPriority: "urgent", Reason: "Late", EscalatedBy: "dr-1", EscalatedAt: now.Add(2 * time.Minute),
		}, domain.DecideEscalateQueueEntryPriority).
			ThenErrorIs(domain.ErrQueueEntryNotWaiting)

		// invalid priority rejected
		specBadPrio := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specBadPrio.Given(eventsv1.PatientCheckedIn{
			QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "normal", CheckedInAt: now,
		}).When("q-1", domain.EscalateQueueEntryPriority{
			QueueEntryID: "q-1", NewPriority: "vip", Reason: "Bad", EscalatedBy: "dr-1", EscalatedAt: now.Add(time.Minute),
		}, domain.DecideEscalateQueueEntryPriority).
			ThenErrorIs(domain.ErrInvalidQueuePriority)

		// same-tier (standard -> normal) and downgrade rejected
		for _, tc := range []struct {
			from   string
			to     string
			reason string
		}{
			{"standard", "normal", "Same rank"},
			{"normal", "normal", "Same tier"},
			{"urgent", "normal", "Downgrade"},
			{"emergency", "urgent", "Downgrade"},
			{"normal", "urgent", "   "},
			{"normal", "urgent", strings.Repeat("x", 201)},
		} {
			s := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
			s.Given(eventsv1.PatientCheckedIn{
				QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: tc.from, CheckedInAt: now,
			}).When("q-1", domain.EscalateQueueEntryPriority{
				QueueEntryID: "q-1", NewPriority: tc.to, Reason: tc.reason, EscalatedBy: "dr-1", EscalatedAt: now.Add(time.Minute),
			}, domain.DecideEscalateQueueEntryPriority).
				ThenErrorIs(domain.ErrInvalidTriageEscalation)
		}
	})

	t.Run("rule 10: call waiting entry emits v2 with current priority and non-waiting rejected", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		spec.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now},
			eventsv1.QueueEntryPriorityEscalated{QueueEntryID: "q-1", PatientID: "p-1", PreviousPriority: "standard", NewPriority: "emergency", Reason: "Urgent symptoms", EscalatedBy: "dr-1", EscalatedAt: now.Add(30 * time.Second)},
		).When("q-1", domain.CallNextPatient{CalledBy: "dr-1", CalledAt: now.Add(time.Minute)}, domain.DecideCallNextPatient).
			Then(eventsv2.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute), Priority: "emergency"})

		specEmpty := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specEmpty.Given().
			When("q-empty", domain.CallNextPatient{CalledBy: "dr-1", CalledAt: now}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrNoWaitingPatientInQueue)
	})

	t.Run("rule 11: cancel waiting or called allowed; terminal or bad reason rejected", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		spec.Given(eventsv1.PatientCheckedIn{
			QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now,
		}).When("q-1", domain.CancelQueueEntry{QueueEntryID: "q-1", Reason: "patient_request", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{QueueEntryID: "q-1", PatientID: "p-1", Reason: "patient_request", CancelledAt: now.Add(time.Minute)})

		specCalled := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specCalled.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now},
			eventsv1.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute)},
		).When("q-1", domain.CancelQueueEntry{QueueEntryID: "q-1", Reason: "staff_request", CancelledAt: now.Add(2 * time.Minute)}, domain.DecideCancelQueueEntry).
			Then(eventsv1.QueueEntryCancelled{QueueEntryID: "q-1", PatientID: "p-1", Reason: "staff_request", CancelledAt: now.Add(2 * time.Minute)})

		specBadReason := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specBadReason.Given(eventsv1.PatientCheckedIn{
			QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now,
		}).When("q-1", domain.CancelQueueEntry{QueueEntryID: "q-1", Reason: "invalid_reason", CancelledAt: now.Add(time.Minute)}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrQueueEntryCannotBeCancelled)

		specTerminal := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specTerminal.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now},
			eventsv1.QueueEntryCancelled{QueueEntryID: "q-1", PatientID: "p-1", Reason: "patient_request", CancelledAt: now.Add(time.Minute)},
		).When("q-1", domain.CancelQueueEntry{QueueEntryID: "q-1", Reason: "duplicate", CancelledAt: now.Add(2 * time.Minute)}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrQueueEntryCannotBeCancelled)
	})

	t.Run("rule 12: no-show strictly from called", func(t *testing.T) {
		t.Parallel()
		specWait := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specWait.Given(eventsv1.PatientCheckedIn{
			QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now,
		}).When("q-1", domain.MarkQueueEntryNoShow{QueueEntryID: "q-1", MarkedAt: now.Add(time.Minute)}, domain.DecideMarkQueueEntryNoShow).
			ThenErrorIs(domain.ErrQueueEntryMustBeCalledBeforeNoShow)

		specCancelled := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specCancelled.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now},
			eventsv1.QueueEntryCancelled{QueueEntryID: "q-1", PatientID: "p-1", Reason: "patient_request", CancelledAt: now.Add(time.Minute)},
		).When("q-1", domain.MarkQueueEntryNoShow{QueueEntryID: "q-1", MarkedAt: now.Add(2 * time.Minute)}, domain.DecideMarkQueueEntryNoShow).
			ThenErrorIs(domain.ErrQueueEntryMustBeCalledBeforeNoShow)

		specAlreadyNoShow := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specAlreadyNoShow.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now},
			eventsv2.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute), Priority: "standard"},
			eventsv1.QueueEntryMarkedNoShow{QueueEntryID: "q-1", PatientID: "p-1", MarkedAt: now.Add(2 * time.Minute)},
		).When("q-1", domain.MarkQueueEntryNoShow{QueueEntryID: "q-1", MarkedAt: now.Add(3 * time.Minute)}, domain.DecideMarkQueueEntryNoShow).
			ThenErrorIs(domain.ErrQueueEntryMustBeCalledBeforeNoShow)

		specCalled := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specCalled.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "standard", CheckedInAt: now},
			eventsv2.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute), Priority: "standard"},
		).When("q-1", domain.MarkQueueEntryNoShow{QueueEntryID: "q-1", MarkedAt: now.Add(2 * time.Minute)}, domain.DecideMarkQueueEntryNoShow).
			Then(eventsv1.QueueEntryMarkedNoShow{QueueEntryID: "q-1", PatientID: "p-1", MarkedAt: now.Add(2 * time.Minute)})
	})

	t.Run("rule 13: record specialist referral is idempotent", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		spec.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "normal", CheckedInAt: now},
			eventsv2.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute), Priority: "normal"},
		).When("q-1", domain.RecordSpecialistReferral{
			QueueEntryID: "q-1", PatientID: "p-1", ConsultationID: "c-1", ReferralSpecialty: "cardiology", RequestedAt: now.Add(2 * time.Minute),
		}, domain.DecideRecordSpecialistReferral).
			Then(eventsv1.SpecialistReferralRecorded{
				QueueEntryID: "q-1", PatientID: "p-1", ConsultationID: "c-1", ReferralSpecialty: "cardiology", RequestedAt: now.Add(2 * time.Minute),
			})

		specNoop := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specNoop.Given(
			eventsv1.PatientCheckedIn{QueueEntryID: "q-1", PatientID: "p-1", ClinicDay: "2026-12-27", QueueNumber: 1, Priority: "normal", CheckedInAt: now},
			eventsv2.PatientCalled{QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now.Add(time.Minute), Priority: "normal"},
			eventsv1.SpecialistReferralRecorded{QueueEntryID: "q-1", PatientID: "p-1", ConsultationID: "c-1", ReferralSpecialty: "cardiology", RequestedAt: now.Add(2 * time.Minute)},
		).When("q-1", domain.RecordSpecialistReferral{
			QueueEntryID: "q-1", PatientID: "p-1", ConsultationID: "c-1", ReferralSpecialty: "cardiology", RequestedAt: now.Add(3 * time.Minute),
		}, domain.DecideRecordSpecialistReferral).
			ThenNoEvents()

		specMissing := spectest.For(t, domain.InitialQueueEntry, domain.EvolveQueueEntry)
		specMissing.Given().
			When("q-missing", domain.RecordSpecialistReferral{
				QueueEntryID: "q-missing", PatientID: "p-1", ConsultationID: "c-1", ReferralSpecialty: "cardiology", RequestedAt: now,
			}, domain.DecideRecordSpecialistReferral).
			ThenErrorIs(domain.ErrQueueEntryNotFound)
	})
}
