package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func strPtr(s string) *string { return &s }

func TestPatientRules(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.Run("rule 1: valid registration with optional email", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
		spec.Given().
			When("p-1", domain.RegisterPatient{
				PatientID:    "p-1",
				FullName:     "Ada Lovelace",
				DateOfBirth:  "1990-01-15",
				ContactPhone: "+1 555-0100",
				ContactEmail: strPtr("  ADA@Example.COM "),
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			Then(eventsv1.PatientRegistered{
				PatientID:    "p-1",
				FullName:     "Ada Lovelace",
				DateOfBirth:  "1990-01-15",
				ContactPhone: "+1 555-0100",
				ContactEmail: strPtr("ada@example.com"),
				RegisteredAt: now,
			})
	})

	t.Run("rule 1: invalid details rejected", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			cmd  domain.RegisterPatient
		}{
			{"empty name", domain.RegisterPatient{PatientID: "p-1", DateOfBirth: "1990-01-01", ContactPhone: "5550100", RegisteredAt: now}},
			{"future dob", domain.RegisterPatient{PatientID: "p-1", FullName: "Ada", DateOfBirth: "2026-12-28", ContactPhone: "5550100", RegisteredAt: now}},
			{"bad dob format", domain.RegisterPatient{PatientID: "p-1", FullName: "Ada", DateOfBirth: "01/02/1990", ContactPhone: "5550100", RegisteredAt: now}},
			{"empty phone", domain.RegisterPatient{PatientID: "p-1", FullName: "Ada", DateOfBirth: "1990-01-01", ContactPhone: "  --- ", RegisteredAt: now}},
			{"invalid email", domain.RegisterPatient{PatientID: "p-1", FullName: "Ada", DateOfBirth: "1990-01-01", ContactPhone: "5550100", ContactEmail: strPtr("not-an-email"), RegisteredAt: now}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
				spec.Given().
					When("p-1", tc.cmd, domain.DecideRegisterPatient).
					ThenErrorIs(domain.ErrInvalidPatientDetails)
			})
		}
	})

	t.Run("rule 2: duplicate registration on existing aggregate rejected", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
		spec.Given(eventsv1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Ada",
			DateOfBirth:  "1990-01-01",
			ContactPhone: "+15550100",
			RegisteredAt: now,
		}).When("p-1", domain.RegisterPatient{
			PatientID:    "p-1",
			FullName:     "Ada",
			DateOfBirth:  "1990-01-01",
			ContactPhone: "+15550100",
			RegisteredAt: now,
		}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrDuplicatePatientIdentity)
	})

	t.Run("rule 4: erase unknown patient rejected", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
		spec.Given().
			When("p-missing", domain.ErasePatientData{PatientID: "p-missing", ErasedAt: now}, domain.DecideErasePatientData).
			ThenErrorIs(domain.ErrPatientNotFound)
	})

	t.Run("rule 4 & 5: erase active patient emits event and scrubs state", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
		spec.Given(eventsv1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Ada",
			DateOfBirth:  "1990-01-01",
			ContactPhone: "+15550100",
			ContactEmail: strPtr("ada@example.com"),
			RegisteredAt: now,
		}).When("p-1", domain.ErasePatientData{PatientID: "p-1", ErasedAt: now.Add(time.Minute)}, domain.DecideErasePatientData).
			Then(eventsv1.PatientPersonalDataErased{PatientID: "p-1", ErasedAt: now.Add(time.Minute)}).
			ThenState(func(s domain.Patient) {
				if s.Status != domain.PatientStatusErased || s.FullName != "" || s.ContactPhone != "" || s.ContactEmail != nil {
					t.Fatalf("expected scrubbed erased state, got %+v", s)
				}
			})
	})

	t.Run("rule 4: re-erase already erased patient is zero-event noop", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
		spec.Given(
			eventsv1.PatientRegistered{PatientID: "p-1", FullName: "Ada", DateOfBirth: "1990-01-01", ContactPhone: "+15550100", RegisteredAt: now},
			eventsv1.PatientPersonalDataErased{PatientID: "p-1", ErasedAt: now.Add(time.Minute)},
		).When("p-1", domain.ErasePatientData{PatientID: "p-1", ErasedAt: now.Add(2 * time.Minute)}, domain.DecideErasePatientData).
			ThenNoEvents()
	})
}
