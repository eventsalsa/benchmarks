package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

const (
	openedAt    = "2026-01-01T10:00:00Z"
	startedAt   = "2026-01-01T10:05:00Z"
	recordedAt  = "2026-01-01T10:10:00Z"
	completedAt = "2026-01-01T10:30:00Z"
	erasedAt    = "2026-01-02T10:00:00Z"
)

func consultationSpec(t *testing.T) *spectest.Spec[domain.Consultation, v1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
}

func openedConsultation() v1.ConsultationOpened {
	return v1.ConsultationOpened{
		ConsultationID: "c-1",
		EntryID:        "e-1",
		PatientID:      "p-1",
		Room:           "room-1",
		OpenedAt:       openedAt,
	}
}

func startedConsultation() v1.ConsultationStarted {
	return v1.ConsultationStarted{
		ConsultationID: "c-1",
		PatientID:      "p-1",
		ClinicianID:    "cl-1",
		BillingRef:     "bill-1",
		StartedAt:      startedAt,
	}
}

func TestConsultationRules(t *testing.T) {
	t.Run("Rule01_open_requires_identifiers", func(t *testing.T) {
		spec := consultationSpec(t)
		spec.When("c-1", domain.OpenConsultation{ConsultationID: " ", EntryID: "e-1", PatientID: "p-1", Room: "room-1", OpenedAt: openedAt}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrInvalidConsultationRequest)
		spec.When("c-2", domain.OpenConsultation{ConsultationID: "c-2", EntryID: "", PatientID: "p-1", Room: "room-1", OpenedAt: openedAt}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrInvalidConsultationRequest)
		spec.When("c-3", domain.OpenConsultation{ConsultationID: "c-3", EntryID: "e-1", PatientID: " ", Room: "room-1", OpenedAt: openedAt}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrInvalidConsultationRequest)
		spec.When("c-4", domain.OpenConsultation{ConsultationID: "c-4", EntryID: "e-1", PatientID: "p-1", Room: " ", OpenedAt: openedAt}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrInvalidConsultationRequest)
	})

	t.Run("Rule02_open_is_idempotent", func(t *testing.T) {
		consultationSpec(t).Given(openedConsultation()).When("c-1", domain.OpenConsultation{
			ConsultationID: "c-1", EntryID: "e-1", PatientID: "p-1", Room: "room-1", OpenedAt: openedAt,
		}, domain.DecideOpenConsultation).ThenNoEvents()
	})

	t.Run("Rule03_open_emits_consultation_opened", func(t *testing.T) {
		consultationSpec(t).When("c-1", domain.OpenConsultation{
			ConsultationID: " c-1 ", EntryID: " e-1 ", PatientID: " p-1 ", Room: " room-1 ", OpenedAt: openedAt,
		}, domain.DecideOpenConsultation).Then(v1.ConsultationOpened{
			ConsultationID: "c-1", EntryID: "e-1", PatientID: "p-1", Room: "room-1", OpenedAt: openedAt,
		})
	})

	t.Run("Rule04_start_requires_known_consultation_and_details", func(t *testing.T) {
		spec := consultationSpec(t)
		spec.When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "cl-1", BillingRef: "bill-1", StartedAt: startedAt}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrUnknownConsultation)
		spec.Given(openedConsultation()).When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: " ", BillingRef: "bill-1", StartedAt: startedAt}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrInvalidBillingReference)
		spec.Given(openedConsultation()).When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "cl-1", BillingRef: " ", StartedAt: startedAt}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrInvalidBillingReference)
	})

	t.Run("Rule05_starting_started_consultation_is_noop", func(t *testing.T) {
		consultationSpec(t).Given(openedConsultation(), startedConsultation()).
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "cl-1", BillingRef: "bill-1", StartedAt: completedAt}, domain.DecideStartConsultation).
			ThenNoEvents()
	})

	t.Run("Rule06_starting_completed_consultation_is_rejected", func(t *testing.T) {
		consultationSpec(t).Given(
			openedConsultation(),
			startedConsultation(),
			v1.ConsultationCompleted{ConsultationID: "c-1", PatientID: "p-1", Outcome: "recovered", CompletedAt: completedAt},
		).When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "cl-1", BillingRef: "bill-1", StartedAt: completedAt}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationCompleted)
	})

	t.Run("Rule07_starting_redacted_consultation_is_rejected", func(t *testing.T) {
		spec := consultationSpec(t)
		spec.Given(openedConsultation(), v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}).
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "cl-1", BillingRef: "bill-1", StartedAt: startedAt}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationRedacted)
		spec.Given(openedConsultation(), startedConsultation(), v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}).
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "cl-1", BillingRef: "bill-1", StartedAt: startedAt}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationRedacted)
	})

	t.Run("Rule08_start_emits_consultation_started", func(t *testing.T) {
		consultationSpec(t).Given(openedConsultation()).
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: " cl-1 ", BillingRef: " bill-1 ", StartedAt: startedAt}, domain.DecideStartConsultation).
			Then(v1.ConsultationStarted{
				ConsultationID: "c-1", PatientID: "p-1", ClinicianID: "cl-1", BillingRef: "bill-1", StartedAt: startedAt,
			})
	})

	t.Run("Rule09_record_note_requires_known_consultation_and_details", func(t *testing.T) {
		spec := consultationSpec(t)
		spec.When("c-1", domain.RecordClinicalNote{ConsultationID: "c-1", NoteID: "n-1", NoteText: "note", RecordedAt: recordedAt}, domain.DecideRecordClinicalNote).
			ThenErrorIs(domain.ErrUnknownConsultation)
		spec.Given(openedConsultation()).When("c-1", domain.RecordClinicalNote{ConsultationID: "c-1", NoteID: " ", NoteText: "note", RecordedAt: recordedAt}, domain.DecideRecordClinicalNote).
			ThenErrorIs(domain.ErrInvalidClinicalNote)
		spec.Given(openedConsultation()).When("c-1", domain.RecordClinicalNote{ConsultationID: "c-1", NoteID: "n-1", NoteText: " ", RecordedAt: recordedAt}, domain.DecideRecordClinicalNote).
			ThenErrorIs(domain.ErrInvalidClinicalNote)
	})

	t.Run("Rule10_record_note_for_erased_patient_is_rejected", func(t *testing.T) {
		consultationSpec(t).Given(
			openedConsultation(),
			v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt},
		).When("c-1", domain.RecordClinicalNote{ConsultationID: "c-1", NoteID: "n-1", NoteText: "note", RecordedAt: recordedAt}, domain.DecideRecordClinicalNote).
			ThenErrorIs(domain.ErrPatientErased)
	})

	t.Run("Rule11_duplicate_note_id_is_noop", func(t *testing.T) {
		consultationSpec(t).Given(
			openedConsultation(),
			v1.ClinicalNoteRecorded{ConsultationID: "c-1", PatientID: "p-1", NoteID: "n-1", NoteText: "note", RecordedAt: recordedAt},
		).When("c-1", domain.RecordClinicalNote{ConsultationID: "c-1", NoteID: "n-1", NoteText: "other", RecordedAt: completedAt}, domain.DecideRecordClinicalNote).
			ThenNoEvents()
	})

	t.Run("Rule12_record_note_emits_clinical_note_recorded", func(t *testing.T) {
		consultationSpec(t).Given(openedConsultation()).
			When("c-1", domain.RecordClinicalNote{ConsultationID: "c-1", NoteID: " n-1 ", NoteText: " stable ", RecordedAt: recordedAt}, domain.DecideRecordClinicalNote).
			Then(v1.ClinicalNoteRecorded{ConsultationID: "c-1", PatientID: "p-1", NoteID: "n-1", NoteText: "stable", RecordedAt: recordedAt})
	})

	t.Run("Rule13_complete_requires_known_consultation_and_outcome", func(t *testing.T) {
		spec := consultationSpec(t)
		spec.When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", Outcome: "recovered", CompletedAt: completedAt}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrUnknownConsultation)
		spec.Given(openedConsultation()).When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", Outcome: " ", CompletedAt: completedAt}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrInvalidOutcome)
	})

	t.Run("Rule14_completing_completed_consultation_is_noop", func(t *testing.T) {
		consultationSpec(t).Given(
			openedConsultation(),
			v1.ConsultationCompleted{ConsultationID: "c-1", PatientID: "p-1", Outcome: "recovered", CompletedAt: completedAt},
		).When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", Outcome: "other", CompletedAt: erasedAt}, domain.DecideCompleteConsultation).
			ThenNoEvents()
	})

	t.Run("Rule15_completing_redacted_consultation_is_rejected", func(t *testing.T) {
		spec := consultationSpec(t)
		spec.Given(openedConsultation(), startedConsultation(), v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}).
			When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", Outcome: "recovered", CompletedAt: completedAt}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationRedacted)
		spec.Given(openedConsultation(), v1.ConsultationCompleted{ConsultationID: "c-1", PatientID: "p-1", Outcome: "recovered", CompletedAt: completedAt}, v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}).
			When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", Outcome: "other", CompletedAt: erasedAt}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationRedacted)
	})

	t.Run("Rule16_complete_emits_consultation_completed", func(t *testing.T) {
		consultationSpec(t).Given(openedConsultation(), startedConsultation()).
			When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", Outcome: " recovered ", CompletedAt: completedAt}, domain.DecideCompleteConsultation).
			Then(v1.ConsultationCompleted{ConsultationID: "c-1", PatientID: "p-1", Outcome: "recovered", CompletedAt: completedAt})
	})

	t.Run("Rule17_redact_emits_pii_free_event_and_flags_state", func(t *testing.T) {
		consultationSpec(t).Given(openedConsultation(), startedConsultation()).
			When("c-1", domain.RedactPatientConsultation{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideRedactPatientConsultation).
			Then(v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}).
			ThenState(func(state domain.Consultation) {
				if !state.Redacted || state.Status != domain.ConsultationStatusRedacted || state.ErasedAt != erasedAt {
					t.Fatalf("expected redacted state, got %+v", state)
				}
			})
	})

	t.Run("Rule18_redacting_redacted_consultation_is_noop", func(t *testing.T) {
		consultationSpec(t).Given(
			openedConsultation(),
			v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt},
		).When("c-1", domain.RedactPatientConsultation{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideRedactPatientConsultation).
			ThenNoEvents()
	})

	t.Run("Rule19_redacting_unknown_consultation_is_rejected", func(t *testing.T) {
		consultationSpec(t).When("unknown", domain.RedactPatientConsultation{ConsultationID: "unknown", PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideRedactPatientConsultation).
			ThenErrorIs(domain.ErrUnknownConsultation)
	})

	t.Run("Rule20_replay_after_erasure_zeroes_notes_and_keeps_billing_ref", func(t *testing.T) {
		consultationSpec(t).Given(
			openedConsultation(),
			startedConsultation(),
			v1.ClinicalNoteRecorded{ConsultationID: "c-1", PatientID: "p-1", NoteID: "n-1", NoteText: "sensitive", RecordedAt: recordedAt},
			v1.ConsultationPatientErased{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt},
		).When("c-1", domain.RedactPatientConsultation{ConsultationID: "c-1", PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideRedactPatientConsultation).
			ThenNoEvents().
			ThenState(func(state domain.Consultation) {
				if len(state.Notes) != 0 {
					t.Fatalf("expected zero-redacted notes after erasure, got %+v", state.Notes)
				}
				if state.BillingRef != "bill-1" {
					t.Fatalf("expected billing reference to remain replayable, got %q", state.BillingRef)
				}
			})
	})
}
