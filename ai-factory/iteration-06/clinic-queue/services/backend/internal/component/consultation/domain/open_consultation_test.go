package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/consultation/domain"
	eventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
)

func TestOpeningRule1PolicyUsesVisitIDAsConsultationID(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	notice := domain.PatientCalledNotice{
		ClinicID:  "c-1",
		VisitID:   "v-1",
		PatientID: "p-1",
		Room:      "101",
		CalledAt:  fixedNow,
	}

	cmd := domain.PatientCalledPolicy(notice)
	want := domain.OpenConsultation{
		ConsultationID: "v-1",
		VisitID:        "v-1",
		PatientID:      "p-1",
		ClinicID:       "c-1",
		Room:           "101",
		OpenedAt:       fixedNow,
	}
	if cmd != want {
		t.Fatalf("PatientCalledPolicy() = %+v, want %+v", cmd, want)
	}
}

func TestOpeningRule2EmitsConsultationOpened(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	cmd := domain.OpenConsultation{
		ConsultationID: "v-1",
		VisitID:        "v-1",
		PatientID:      "p-1",
		ClinicID:       "c-1",
		Room:           "101",
		OpenedAt:       fixedNow,
	}

	spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
		When("v-1", cmd, domain.DecideOpenConsultation).
		Then(eventsv1.ConsultationOpened{
			ConsultationID: "v-1",
			VisitID:        "v-1",
			PatientID:      "p-1",
			ClinicID:       "c-1",
			Room:           "101",
			OpenedAt:       fixedNow,
		}).
		ThenState(func(state domain.Consultation) {
			if state.Status != domain.StatusOpened {
				t.Fatalf("status = %q, want %q", state.Status, domain.StatusOpened)
			}
		})
}

func TestOpeningRule3DuplicateOpenConsultationIsNoop(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	opened := eventsv1.ConsultationOpened{
		ConsultationID: "v-1",
		VisitID:        "v-1",
		PatientID:      "p-1",
		ClinicID:       "c-1",
		Room:           "101",
		OpenedAt:       fixedNow,
	}

	spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
		Given(opened).
		When("v-1", domain.OpenConsultation{
			ConsultationID: "v-1",
			VisitID:        "v-1",
			PatientID:      "p-1",
			ClinicID:       "c-1",
			Room:           "101",
			OpenedAt:       fixedNow.Add(time.Minute),
		}, domain.DecideOpenConsultation).
		ThenNoEvents()
}
