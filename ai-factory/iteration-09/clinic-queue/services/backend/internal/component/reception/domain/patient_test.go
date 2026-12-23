package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

func TestRegisterPatientBoundaries(t *testing.T) {
	spec := spectest.For[domain.PatientState, any](t, domain.InitialPatientState, domain.EvolvePatient)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

	t.Run("rule 1 emits patient registered", func(t *testing.T) {
		spec.When("p1", domain.RegisterPatient{
			PatientID: "p1", FullName: " Ada Lovelace ", DateOfBirth: "1990-01-02",
			Email: " ADA@Example.com ", Phone: "555-0100", RegisteredAt: now,
		}, domain.DecideRegisterPatient).
			Then(eventsv1.PatientRegistered{
				PatientID: "p1", FullName: "Ada Lovelace", DateOfBirth: "1990-01-02",
				Email: "ada@example.com", Phone: "555-0100", RegisteredAt: now,
			}).
			ThenState(func(state domain.PatientState) {
				if state.Status != domain.PatientStatusRegistered || state.Email != "ada@example.com" {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
	})

	t.Run("rule 2 already registered is refused", func(t *testing.T) {
		spec.Given(eventsv1.PatientRegistered{PatientID: "p1", RegisteredAt: now}).
			When("p1", domain.RegisterPatient{PatientID: "p1", FullName: "Ada", DateOfBirth: "1990-01-02", Email: "ada@example.com", Phone: "1", RegisteredAt: now}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrPatientAlreadyExists)
		spec.Given(eventsv1.PatientErased{PatientID: "p1", ErasedAt: now}).
			When("p1", domain.RegisterPatient{PatientID: "p1", FullName: "Ada", DateOfBirth: "1990-01-02", Email: "ada@example.com", Phone: "1", RegisteredAt: now}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrPatientAlreadyExists)
	})

	t.Run("rule 3 invalid profile is refused", func(t *testing.T) {
		valid := domain.RegisterPatient{
			PatientID: "p1", FullName: "Ada", DateOfBirth: "1990-01-02",
			Email: "ada@example.com", Phone: "555", RegisteredAt: now,
		}
		cases := []struct {
			name string
			cmd  domain.RegisterPatient
		}{
			{"empty patient id", func() domain.RegisterPatient { c := valid; c.PatientID = " "; return c }()},
			{"empty name", func() domain.RegisterPatient { c := valid; c.FullName = " "; return c }()},
			{"empty email", func() domain.RegisterPatient { c := valid; c.Email = ""; return c }()},
			{"empty phone", func() domain.RegisterPatient { c := valid; c.Phone = ""; return c }()},
			{"email without at", func() domain.RegisterPatient { c := valid; c.Email = "ada.example.com"; return c }()},
			{"email with whitespace", func() domain.RegisterPatient { c := valid; c.Email = "ada @example.com"; return c }()},
			{"invalid date", func() domain.RegisterPatient { c := valid; c.DateOfBirth = "1990-13-40"; return c }()},
			{"future date", func() domain.RegisterPatient { c := valid; c.DateOfBirth = "2026-12-24"; return c }()},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.When("p1", tc.cmd, domain.DecideRegisterPatient).ThenErrorIs(domain.ErrInvalidPatientProfile)
			})
		}
	})

	t.Run("rule 3 date of birth equal to registration date is accepted", func(t *testing.T) {
		spec.When("p1", domain.RegisterPatient{
			PatientID: "p1", FullName: "Ada", DateOfBirth: "2026-12-23",
			Email: "ada@example.com", Phone: "555", RegisteredAt: now,
		}, domain.DecideRegisterPatient).Then(eventsv1.PatientRegistered{
			PatientID: "p1", FullName: "Ada", DateOfBirth: "2026-12-23",
			Email: "ada@example.com", Phone: "555", RegisteredAt: now,
		})
	})
}

func TestErasePatientBoundaries(t *testing.T) {
	spec := spectest.For[domain.PatientState, any](t, domain.InitialPatientState, domain.EvolvePatient)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	registered := eventsv1.PatientRegistered{
		PatientID: "p1", FullName: "Ada", DateOfBirth: "1990-01-02",
		Email: "ada@example.com", Phone: "555", RegisteredAt: now,
	}

	t.Run("rule 6 missing patient refused", func(t *testing.T) {
		spec.When("p1", domain.ErasePatient{PatientID: "p1", ErasedAt: now}, domain.DecideErasePatient).
			ThenErrorIs(domain.ErrPatientNotFound)
	})

	t.Run("rule 7 repeated erasure is a no-op", func(t *testing.T) {
		spec.Given(registered, eventsv1.PatientErased{PatientID: "p1", ErasedAt: now}).
			When("p1", domain.ErasePatient{PatientID: "p1", ErasedAt: now.Add(time.Hour)}, domain.DecideErasePatient).
			ThenNoEvents()
	})

	t.Run("rule 8 active patient emits erased and redacts personal state", func(t *testing.T) {
		erasedAt := now.Add(time.Minute)
		spec.Given(registered).
			When("p1", domain.ErasePatient{PatientID: "p1", ErasedAt: erasedAt}, domain.DecideErasePatient).
			Then(eventsv1.PatientErased{PatientID: "p1", ErasedAt: erasedAt}).
			ThenState(func(state domain.PatientState) {
				if state.Status != domain.PatientStatusErased {
					t.Fatalf("status = %q", state.Status)
				}
				if state.FullName != "" || state.DateOfBirth != "" || state.Email != "" || state.Phone != "" {
					t.Fatalf("personal fields not redacted: %+v", state)
				}
			})
	})

	t.Run("rule 9 zero erasure timestamp refused and non-zero accepted", func(t *testing.T) {
		spec.Given(registered).
			When("p1", domain.ErasePatient{PatientID: "p1", ErasedAt: time.Time{}}, domain.DecideErasePatient).
			ThenErrorIs(domain.ErrInvalidEraseTimestamp)
		spec.Given(registered).
			When("p1", domain.ErasePatient{PatientID: "p1", ErasedAt: time.Unix(1, 0).UTC()}, domain.DecideErasePatient).
			Then(eventsv1.PatientErased{PatientID: "p1", ErasedAt: time.Unix(1, 0).UTC()})
	})
}
