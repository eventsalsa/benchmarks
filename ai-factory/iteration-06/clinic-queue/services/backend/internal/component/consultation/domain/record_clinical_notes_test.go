package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/consultation/domain"
	eventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
)

func openedConsultation(fixedNow time.Time) eventsv1.ConsultationOpened {
	return eventsv1.ConsultationOpened{
		ConsultationID: "v-1",
		VisitID:        "v-1",
		PatientID:      "p-1",
		ClinicID:       "c-1",
		Room:           "101",
		OpenedAt:       fixedNow,
	}
}

func TestClinicalNotesRule1RequiresOpenedConsultation(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
		When("v-1", domain.RecordClinicalNotes{
			ConsultationID: "v-1",
			Notes:          "stable",
			RecordedAt:     fixedNow,
		}, domain.DecideRecordClinicalNotes).
		ThenErrorIs(domain.ErrConsultationNotFound)
}

func TestClinicalNotesRule2RequiresNonEmptyTrimmedNotes(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)

	for _, notes := range []string{"", "   \t\n "} {
		spec.Given(openedConsultation(fixedNow)).
			When("v-1", domain.RecordClinicalNotes{
				ConsultationID: "v-1",
				Notes:          notes,
				RecordedAt:     fixedNow.Add(time.Minute),
			}, domain.DecideRecordClinicalNotes).
			ThenErrorIs(domain.ErrMissingClinicalNotes)
	}
}

func TestClinicalNotesRule3EmitsPatientScopedNotesEvent(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
		Given(openedConsultation(fixedNow)).
		When("v-1", domain.RecordClinicalNotes{
			ConsultationID: "v-1",
			Notes:          "  patient stable  ",
			RecordedAt:     fixedNow.Add(time.Minute),
		}, domain.DecideRecordClinicalNotes).
		Then(eventsv1.ClinicalNotesRecorded{
			ConsultationID: "v-1",
			PatientID:      "p-1",
			Notes:          "patient stable",
			RecordedAt:     fixedNow.Add(time.Minute),
		}).
		ThenState(func(state domain.Consultation) {
			if state.Status != domain.StatusNotesRecorded || state.Notes != "patient stable" {
				t.Fatalf("unexpected consultation state: %+v", state)
			}
		})
}
