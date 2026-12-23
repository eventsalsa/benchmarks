package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

func TestConsultationPatientBoundaries(t *testing.T) {
	spec := spectest.For[domain.ConsultationPatientState, any](t, domain.InitialConsultationPatientState, domain.EvolveConsultationPatient)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	registered := eventsv1.ConsultationPatientRegistered{
		PatientID: "p1", FullName: "Ada", DateOfBirth: "1990-01-02",
		Email: "ada@example.com", Phone: "555", SyncedAt: now,
	}

	t.Run("rule 1 registers consultation patient", func(t *testing.T) {
		spec.When("p1", domain.RegisterConsultationPatient{
			PatientID: "p1", FullName: " Ada ", DateOfBirth: "1990-01-02",
			Email: " ADA@Example.com ", Phone: "555", SyncedAt: now,
		}, domain.DecideRegisterConsultationPatient).
			Then(registered).
			ThenState(func(state domain.ConsultationPatientState) {
				if state.Status != domain.ConsultationPatientStatusRegistered || state.Email != "ada@example.com" {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
	})

	t.Run("rule 2 repeated registration is a no-op", func(t *testing.T) {
		spec.Given(registered).
			When("p1", domain.RegisterConsultationPatient{PatientID: "p1", FullName: "Other", SyncedAt: now}, domain.DecideRegisterConsultationPatient).
			ThenNoEvents()
	})

	t.Run("rule 3 registration after erasure refused", func(t *testing.T) {
		spec.Given(registered, eventsv1.ConsultationPatientErased{PatientID: "p1", ErasedAt: now}).
			When("p1", domain.RegisterConsultationPatient{PatientID: "p1", FullName: "Ada", SyncedAt: now}, domain.DecideRegisterConsultationPatient).
			ThenErrorIs(domain.ErrConsultationPatientErased)
	})

	t.Run("rule 4 invalid consultation patient refused", func(t *testing.T) {
		erased := eventsv1.ConsultationPatientErased{PatientID: "p1", ErasedAt: now}
		spec.When(" ", domain.RegisterConsultationPatient{PatientID: " ", FullName: "Ada"}, domain.DecideRegisterConsultationPatient).
			ThenErrorIs(domain.ErrInvalidConsultationPatient)
		spec.When(" ", domain.EraseConsultationPatient{PatientID: " ", ErasedAt: now}, domain.DecideEraseConsultationPatient).
			ThenErrorIs(domain.ErrInvalidConsultationPatient)
		spec.Given(registered).
			When("p1", domain.RegisterConsultationPatient{PatientID: " ", FullName: "Ada", SyncedAt: now}, domain.DecideRegisterConsultationPatient).
			ThenErrorIs(domain.ErrInvalidConsultationPatient)
		spec.Given(registered, erased).
			When("p1", domain.RegisterConsultationPatient{PatientID: " ", FullName: "Ada", SyncedAt: now}, domain.DecideRegisterConsultationPatient).
			ThenErrorIs(domain.ErrInvalidConsultationPatient)
		spec.Given(registered, erased).
			When("p1", domain.EraseConsultationPatient{PatientID: " ", ErasedAt: now}, domain.DecideEraseConsultationPatient).
			ThenErrorIs(domain.ErrInvalidConsultationPatient)
	})

	t.Run("rule 6 erasure before registration records tombstone", func(t *testing.T) {
		spec.When("p1", domain.EraseConsultationPatient{PatientID: "p1", ErasedAt: now}, domain.DecideEraseConsultationPatient).
			Then(eventsv1.ConsultationPatientErased{PatientID: "p1", ErasedAt: now}).
			ThenState(func(state domain.ConsultationPatientState) {
				if state.Status != domain.ConsultationPatientStatusErased {
					t.Fatalf("status = %q", state.Status)
				}
			})
	})

	t.Run("rule 7 repeated erasure is a no-op", func(t *testing.T) {
		spec.Given(registered, eventsv1.ConsultationPatientErased{PatientID: "p1", ErasedAt: now}).
			When("p1", domain.EraseConsultationPatient{PatientID: "p1", ErasedAt: now.Add(time.Hour)}, domain.DecideEraseConsultationPatient).
			ThenNoEvents()
	})

	t.Run("rules 8 and 9 erasure emits event and redacts profile state", func(t *testing.T) {
		erasedAt := now.Add(time.Minute)
		spec.Given(registered).
			When("p1", domain.EraseConsultationPatient{PatientID: "p1", ErasedAt: erasedAt}, domain.DecideEraseConsultationPatient).
			Then(eventsv1.ConsultationPatientErased{PatientID: "p1", ErasedAt: erasedAt}).
			ThenState(func(state domain.ConsultationPatientState) {
				if state.Status != domain.ConsultationPatientStatusErased {
					t.Fatalf("status = %q", state.Status)
				}
				if state.FullName != "" || state.DateOfBirth != "" || state.Email != "" || state.Phone != "" {
					t.Fatalf("personal fields not redacted: %+v", state)
				}
			})
	})
}

func TestConsultationRecordBoundaries(t *testing.T) {
	spec := spectest.For[domain.ConsultationState, any](t, domain.InitialConsultationState, domain.EvolveConsultation)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	valid := domain.RecordConsultation{
		ConsultationID: "c1", PatientID: "p1", ClinicianID: "d1",
		Notes: "stable", Diagnosis: "healthy", RecordedAt: now,
	}
	recorded := eventsv1.ConsultationRecorded{
		ConsultationID: "c1", PatientID: "p1", ClinicianID: "d1",
		Notes: "stable", Diagnosis: "healthy", RecordedAt: now,
	}

	t.Run("rule 10 records consultation", func(t *testing.T) {
		spec.When("c1", valid, domain.DecideRecordConsultation).
			Then(recorded).
			ThenState(func(state domain.ConsultationState) {
				if !state.Exists || state.Notes != "stable" || state.Diagnosis != "healthy" {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
	})

	t.Run("rule 11 duplicate consultation refused", func(t *testing.T) {
		spec.Given(recorded).
			When("c1", valid, domain.DecideRecordConsultation).
			ThenErrorIs(domain.ErrConsultationAlreadyExists)
	})

	t.Run("rule 12 invalid consultation refused", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.RecordConsultation
		}{
			{"empty consultation", func() domain.RecordConsultation { c := valid; c.ConsultationID = " "; return c }()},
			{"empty patient", func() domain.RecordConsultation { c := valid; c.PatientID = ""; return c }()},
			{"empty clinician", func() domain.RecordConsultation { c := valid; c.ClinicianID = " "; return c }()},
			{"empty notes", func() domain.RecordConsultation { c := valid; c.Notes = " "; return c }()},
			{"empty diagnosis", func() domain.RecordConsultation { c := valid; c.Diagnosis = ""; return c }()},
			{"zero recorded time", func() domain.RecordConsultation { c := valid; c.RecordedAt = time.Time{}; return c }()},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.When("c1", tc.cmd, domain.DecideRecordConsultation).ThenErrorIs(domain.ErrInvalidConsultation)
			})
		}
	})
}
