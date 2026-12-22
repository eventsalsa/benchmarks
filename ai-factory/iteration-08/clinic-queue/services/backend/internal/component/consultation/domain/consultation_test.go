package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinic-queue/backend/internal/component/consultation/domain"
	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

var consultationTime = time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)

func newConsultationSpec(t *testing.T) *spectest.Spec[domain.ConsultationState, v1.Event] {
	t.Helper()
	return spectest.For[domain.ConsultationState, v1.Event](t, domain.InitialConsultation, domain.EvolveConsultation)
}

func startedEvent() v1.ConsultationStarted {
	return v1.ConsultationStarted{
		ConsultationID:     "cons-1",
		PatientID:          "pat-1",
		Room:               "Room 1",
		PatientDisplayName: "Ada Lovelace",
		StartedAt:          consultationTime,
	}
}

func TestStartConsultation(t *testing.T) {
	spec := newConsultationSpec(t)
	cmd := domain.StartConsultation{
		ConsultationID:     "cons-1",
		PatientID:          "pat-1",
		Room:               "Room 1",
		PatientDisplayName: "Ada Lovelace",
		StartedAt:          consultationTime,
	}
	spec.When("cons-1", cmd, domain.DecideStartConsultation).
		Then(startedEvent()).
		ThenState(func(state domain.ConsultationState) {
			if !state.Started || state.PatientID != "pat-1" {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(startedEvent()).
		When("cons-1", cmd, domain.DecideStartConsultation).
		ThenNoEvents()

	erased := v1.PatientRecordsErased{PatientID: "pat-1", ErasedAt: consultationTime}
	spec.Given(startedEvent(), erased).
		When("cons-1", cmd, domain.DecideStartConsultation).
		ThenErrorIs(domain.ErrPatientErased)
	erasedState := domain.EvolveConsultation(domain.InitialConsultation("cons-1"), startedEvent())
	erasedState = domain.EvolveConsultation(erasedState, erased)
	if !erasedState.Erased || erasedState.PatientDisplayName != "" || len(erasedState.Notes) != 0 {
		t.Fatalf("erased state must be redacted: %+v", erasedState)
	}
}

func TestRecordClinicalNote(t *testing.T) {
	spec := newConsultationSpec(t)
	cmd := domain.RecordClinicalNote{
		ConsultationID: "cons-1",
		PatientID:      "pat-1",
		NoteText:       "Blood pressure normal",
		RecordedAt:     consultationTime,
	}
	want := v1.ClinicalNoteRecorded{
		ConsultationID: "cons-1",
		PatientID:      "pat-1",
		NoteText:       "Blood pressure normal",
		RecordedAt:     consultationTime,
	}
	spec.Given(startedEvent()).
		When("cons-1", cmd, domain.DecideRecordClinicalNote).
		Then(want)

	spec.When("cons-1", cmd, domain.DecideRecordClinicalNote).
		ThenErrorIs(domain.ErrConsultationNotFound)

	completed := v1.ConsultationCompleted{ConsultationID: "cons-1", CompletedAt: consultationTime}
	spec.Given(startedEvent(), completed).
		When("cons-1", cmd, domain.DecideRecordClinicalNote).
		ThenErrorIs(domain.ErrConsultationCompleted)

	mismatch := domain.RecordClinicalNote{
		ConsultationID: "cons-1",
		PatientID:      "pat-2",
		NoteText:       "Other",
		RecordedAt:     consultationTime,
	}
	spec.Given(startedEvent()).
		When("cons-1", mismatch, domain.DecideRecordClinicalNote).
		ThenErrorIs(domain.ErrConsultationPatientMismatch)

	erased := v1.PatientRecordsErased{PatientID: "pat-1", ErasedAt: consultationTime}
	spec.Given(startedEvent(), erased).
		When("cons-1", cmd, domain.DecideRecordClinicalNote).
		ThenErrorIs(domain.ErrPatientErased)
}

func TestCompleteConsultation(t *testing.T) {
	spec := newConsultationSpec(t)
	cmd := domain.CompleteConsultation{ConsultationID: "cons-1", CompletedAt: consultationTime}
	want := v1.ConsultationCompleted{ConsultationID: "cons-1", CompletedAt: consultationTime}
	spec.Given(startedEvent()).
		When("cons-1", cmd, domain.DecideCompleteConsultation).
		Then(want)

	spec.Given(startedEvent(), want).
		When("cons-1", cmd, domain.DecideCompleteConsultation).
		ThenNoEvents()

	spec.When("cons-1", cmd, domain.DecideCompleteConsultation).
		ThenErrorIs(domain.ErrConsultationNotFound)

	erased := v1.PatientRecordsErased{PatientID: "pat-1", ErasedAt: consultationTime}
	spec.Given(startedEvent(), erased).
		When("cons-1", cmd, domain.DecideCompleteConsultation).
		ThenErrorIs(domain.ErrPatientErased)
}

func TestErasePatientRecords(t *testing.T) {
	spec := newConsultationSpec(t)
	cmd := domain.ErasePatientRecords{PatientID: "pat-1", ErasedAt: consultationTime}
	want := v1.PatientRecordsErased{PatientID: "pat-1", ErasedAt: consultationTime}
	spec.When("erasure:pat-1", cmd, domain.DecideErasePatientRecords).
		Then(want).
		ThenState(func(state domain.ConsultationState) {
			if !state.Erased {
				t.Fatalf("expected erased state, got %+v", state)
			}
		})

	spec.Given(want).
		When("erasure:pat-1", cmd, domain.DecideErasePatientRecords).
		ThenNoEvents()
}
