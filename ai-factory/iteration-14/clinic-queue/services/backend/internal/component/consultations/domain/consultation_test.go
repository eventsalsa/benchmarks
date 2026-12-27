package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
)

func strPtr(s string) *string { return &s }

func TestConsultationRules(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.Run("rule 1: prepare emits v2 with optional triage priority and is idempotent", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		spec.Given().
			When("c-1", domain.PrepareConsultation{
				ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now, TriagePriority: strPtr("emergency"),
			}, domain.DecidePrepareConsultation).
			Then(eventsv2.ConsultationPrepared{
				ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now, TriagePriority: strPtr("emergency"),
			})

		specNoop := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specNoop.Given(eventsv1.ConsultationPrepared{
			ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now,
		}).When("c-1", domain.PrepareConsultation{
			ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now,
		}, domain.DecidePrepareConsultation).
			ThenNoEvents()
	})

	t.Run("rule 3: start strictly from awaiting_start", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		spec.Given(eventsv2.ConsultationPrepared{
			ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now, TriagePriority: strPtr("urgent"),
		}).When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "dr-2", StartedAt: now.Add(time.Minute)}, domain.DecideStartConsultation).
			Then(eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-2", StartedAt: now.Add(time.Minute)})

		specBad := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specBad.Given().
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "dr-2", StartedAt: now}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationNotAwaitingStart)
	})

	t.Run("rule 4: note requires in_progress and non-erased patient", func(t *testing.T) {
		t.Parallel()
		specErased := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specErased.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
		).When("c-1", domain.RecordConsultationNote{
			ConsultationID: "c-1", NoteID: "n-1", ClinicianID: "dr-1", NoteText: "secret", RecordedAt: now.Add(2 * time.Minute), PatientErased: true,
		}, domain.DecideRecordConsultationNote).
			ThenErrorIs(domain.ErrPatientPersonalDataErased)

		specOK := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specOK.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
		).When("c-1", domain.RecordConsultationNote{
			ConsultationID: "c-1", NoteID: "n-1", ClinicianID: "dr-1", NoteText: "Patient reports mild cough", RecordedAt: now.Add(2 * time.Minute),
		}, domain.DecideRecordConsultationNote).
			Then(eventsv1.ConsultationNoteRecorded{
				ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", NoteText: "Patient reports mild cough", RecordedAt: now.Add(2 * time.Minute),
			})
	})

	t.Run("rule 5 & 6: outcome validation, erased rejection, and update while in_progress", func(t *testing.T) {
		t.Parallel()
		specBadCode := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specBadCode.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
		).When("c-1", domain.RecordConsultationOutcome{
			ConsultationID: "c-1", ClinicianID: "dr-1", OutcomeCode: "unknown_code", RecordedAt: now.Add(2 * time.Minute),
		}, domain.DecideRecordConsultationOutcome).
			ThenErrorIs(domain.ErrInvalidOutcomeCode)

		specErased := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specErased.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
		).When("c-1", domain.RecordConsultationOutcome{
			ConsultationID: "c-1", ClinicianID: "dr-1", OutcomeCode: "resolved", PatientErased: true, RecordedAt: now.Add(2 * time.Minute),
		}, domain.DecideRecordConsultationOutcome).
			ThenErrorIs(domain.ErrPatientPersonalDataErased)

		specUpdate := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specUpdate.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", OutcomeSummary: strPtr("Initial"), RecordedAt: now.Add(2 * time.Minute)},
		).When("c-1", domain.RecordConsultationOutcome{
			ConsultationID: "c-1", ClinicianID: "dr-1", OutcomeCode: "follow_up_required", OutcomeSummary: strPtr("Updated"), RecordedAt: now.Add(3 * time.Minute),
		}, domain.DecideRecordConsultationOutcome).
			Then(eventsv1.ConsultationOutcomeRecorded{
				ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "follow_up_required", OutcomeSummary: strPtr("Updated"), RecordedAt: now.Add(3 * time.Minute),
			}).
			ThenState(func(s domain.Consultation) {
				if s.OutcomeCode == nil || *s.OutcomeCode != "follow_up_required" || s.OutcomeSummary == nil || *s.OutcomeSummary != "Updated" {
					t.Fatalf("expected updated outcome state, got %+v", s)
				}
			})
	})

	t.Run("rule 7: complete requires outcome, validates referral rules, and blocks further writes", func(t *testing.T) {
		t.Parallel()
		specNoOutcome := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specNoOutcome.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
		).When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(2 * time.Minute)}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrOutcomeRequiredBeforeCompletion)

		specComplete := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specComplete.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", RecordedAt: now.Add(2 * time.Minute)},
		).When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(3 * time.Minute)}, domain.DecideCompleteConsultation).
			Then(eventsv2.ConsultationCompleted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", CompletedAt: now.Add(3 * time.Minute)})

		// Referred without specialty or unknown specialty -> ErrInvalidReferralDetails
		for _, spec := range []*string{nil, strPtr(""), strPtr("astrology")} {
			s := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
			s.Given(
				eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
				eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
				eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "referred", RecordedAt: now.Add(2 * time.Minute)},
			).When("c-1", domain.CompleteConsultation{
				ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(3 * time.Minute), ReferralSpecialty: spec,
			}, domain.DecideCompleteConsultation).
				ThenErrorIs(domain.ErrInvalidReferralDetails)
		}

		// Non-referred with referral_specialty or referral_notes -> ErrInvalidReferralDetails
		for _, tc := range []struct {
			spec  *string
			notes *string
		}{
			{strPtr("cardiology"), nil},
			{nil, strPtr("notes")},
		} {
			s := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
			s.Given(
				eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
				eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
				eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", RecordedAt: now.Add(2 * time.Minute)},
			).When("c-1", domain.CompleteConsultation{
				ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(3 * time.Minute), ReferralSpecialty: tc.spec, ReferralNotes: tc.notes,
			}, domain.DecideCompleteConsultation).
				ThenErrorIs(domain.ErrInvalidReferralDetails)
		}

		// Referred with referral_notes on erased patient -> ErrPatientPersonalDataErased
		specRefErased := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specRefErased.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "referred", RecordedAt: now.Add(2 * time.Minute)},
		).When("c-1", domain.CompleteConsultation{
			ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(3 * time.Minute),
			ReferralSpecialty: strPtr("cardiology"), ReferralNotes: strPtr("sensitive"), PatientErased: true,
		}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrPatientPersonalDataErased)

		// Referred valid -> emits ConsultationCompleted v2 AND ReferralRequested v1 (no notes!)
		specRefOK := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specRefOK.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "referred", RecordedAt: now.Add(2 * time.Minute)},
		).When("c-1", domain.CompleteConsultation{
			ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(3 * time.Minute),
			ReferralSpecialty: strPtr("cardiology"), ReferralNotes: strPtr("Echo follow-up"),
		}, domain.DecideCompleteConsultation).
			Then(
				eventsv2.ConsultationCompleted{
					ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1",
					OutcomeCode: "referred", ReferralSpecialty: strPtr("cardiology"), ReferralNotes: strPtr("Echo follow-up"), CompletedAt: now.Add(3 * time.Minute),
				},
				eventsv1.ReferralRequested{
					ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1",
					ReferralSpecialty: "cardiology", RequestedBy: "dr-1", RequestedAt: now.Add(3 * time.Minute),
				},
			)

		specNoteAfter := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specNoteAfter.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", RecordedAt: now.Add(2 * time.Minute)},
			eventsv2.ConsultationCompleted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", CompletedAt: now.Add(3 * time.Minute)},
		).When("c-1", domain.RecordConsultationNote{ConsultationID: "c-1", NoteID: "n-1", ClinicianID: "dr-1", NoteText: "late", RecordedAt: now.Add(4 * time.Minute)}, domain.DecideRecordConsultationNote).
			ThenErrorIs(domain.ErrConsultationNotInProgress)

		specOutcomeAfter := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specOutcomeAfter.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", RecordedAt: now.Add(2 * time.Minute)},
			eventsv2.ConsultationCompleted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", CompletedAt: now.Add(3 * time.Minute)},
		).When("c-1", domain.RecordConsultationOutcome{ConsultationID: "c-1", ClinicianID: "dr-1", OutcomeCode: "referred", RecordedAt: now.Add(4 * time.Minute)}, domain.DecideRecordConsultationOutcome).
			ThenErrorIs(domain.ErrConsultationNotInProgress)

		specCompleteAfter := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
		specCompleteAfter.Given(
			eventsv2.ConsultationPrepared{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", CalledBy: "dr-1", CalledAt: now},
			eventsv1.ConsultationStarted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", StartedAt: now.Add(time.Minute)},
			eventsv1.ConsultationOutcomeRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", RecordedAt: now.Add(2 * time.Minute)},
			eventsv2.ConsultationCompleted{ConsultationID: "c-1", QueueEntryID: "q-1", PatientID: "p-1", ClinicianID: "dr-1", OutcomeCode: "resolved", CompletedAt: now.Add(3 * time.Minute)},
		).When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", ClinicianID: "dr-1", CompletedAt: now.Add(4 * time.Minute)}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationNotInProgress)
	})

	t.Run("rule 8: privacy record erasure is idempotent", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialPatientPrivacyRecord, domain.EvolvePatientPrivacyRecord)
		spec.Given().
			When("p-1", domain.EraseConsultationPatientData{PatientID: "p-1", ErasedAt: now}, domain.DecideEraseConsultationPatientData).
			Then(eventsv1.ConsultationPatientDataErased{PatientID: "p-1", ErasedAt: now})

		specNoop := spectest.For(t, domain.InitialPatientPrivacyRecord, domain.EvolvePatientPrivacyRecord)
		specNoop.Given(eventsv1.ConsultationPatientDataErased{PatientID: "p-1", ErasedAt: now}).
			When("p-1", domain.EraseConsultationPatientData{PatientID: "p-1", ErasedAt: now.Add(time.Minute)}, domain.DecideEraseConsultationPatientData).
			ThenNoEvents()
	})
}
