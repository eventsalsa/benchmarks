package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func TestPatientRules(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)

	t.Run("Rule1_RegisterValidPatient_AndCanonicalizeEmail", func(t *testing.T) {
		spec.Given().
			When("p-1", domain.RegisterPatient{
				PatientID:    "p-1",
				FullName:     "  Alice Smith  ",
				Email:        "  Alice.Smith@Example.COM  ",
				Phone:        " +1-555-0100 ",
				DateOfBirth:  "1990-05-14",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			Then(eventsv1.PatientRegistered{
				PatientID:    "p-1",
				FullName:     "Alice Smith",
				Email:        "alice.smith@example.com",
				Phone:        "+1-555-0100",
				DateOfBirth:  "1990-05-14",
				RegisteredAt: now,
			})
	})

	t.Run("Rule1_RejectsInvalidDetails", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.RegisterPatient
		}{
			{"blank name", domain.RegisterPatient{PatientID: "p-1", FullName: "   ", Email: "a@b.com", Phone: "123", DateOfBirth: "1990-01-01", RegisteredAt: now}},
			{"invalid email", domain.RegisterPatient{PatientID: "p-1", FullName: "Alice", Email: "not-an-email", Phone: "123", DateOfBirth: "1990-01-01", RegisteredAt: now}},
			{"email without dot", domain.RegisterPatient{PatientID: "p-1", FullName: "Alice", Email: "a@localhost", Phone: "123", DateOfBirth: "1990-01-01", RegisteredAt: now}},
			{"blank phone", domain.RegisterPatient{PatientID: "p-1", FullName: "Alice", Email: "a@b.com", Phone: "", DateOfBirth: "1990-01-01", RegisteredAt: now}},
			{"bad dob format", domain.RegisterPatient{PatientID: "p-1", FullName: "Alice", Email: "a@b.com", Phone: "123", DateOfBirth: "14-05-1990", RegisteredAt: now}},
			{"future dob", domain.RegisterPatient{PatientID: "p-1", FullName: "Alice", Email: "a@b.com", Phone: "123", DateOfBirth: "2026-12-28", RegisteredAt: now}},
			{"zero timestamp", domain.RegisterPatient{PatientID: "p-1", FullName: "Alice", Email: "a@b.com", Phone: "123", DateOfBirth: "1990-01-01"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				s := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
				s.Given().
					When("p-1", tc.cmd, domain.DecideRegisterPatient).
					ThenErrorIs(domain.ErrInvalidPatientDetails)
			})
		}
	})

	t.Run("Rule2_RejectsDuplicateEmail", func(t *testing.T) {
		spec.Given().
			When("p-2", domain.RegisterPatient{
				PatientID:    "p-2",
				FullName:     "Bob Jones",
				Email:        "alice.smith@example.com",
				Phone:        "+1-555-0101",
				DateOfBirth:  "1988-02-02",
				RegisteredAt: now,
				EmailExists:  true,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrDuplicatePatientEmail)

		spec.Given(eventsv1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Alice",
			Email:        "a@b.com",
			Phone:        "123",
			DateOfBirth:  "1990-01-01",
			RegisteredAt: now,
		}).
			When("p-1", domain.RegisterPatient{
				PatientID:    "p-1",
				FullName:     "Alice",
				Email:        "a@b.com",
				Phone:        "123",
				DateOfBirth:  "1990-01-01",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrDuplicatePatientEmail)
	})

	t.Run("Rule5_ErasePatient_RejectsUnknown_IdempotentWhenErased", func(t *testing.T) {
		spec.Given().
			When("p-missing", domain.ErasePatient{PatientID: "p-missing", Reason: "gdpr", ErasedAt: now}, domain.DecideErasePatient).
			ThenErrorIs(domain.ErrPatientNotFound)

		spec.Given(eventsv1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Alice",
			Email:        "a@b.com",
			Phone:        "123",
			DateOfBirth:  "1990-01-01",
			RegisteredAt: now,
		}).
			When("p-1", domain.ErasePatient{PatientID: "p-1", Reason: "gdpr_request", ErasedAt: now.Add(time.Minute)}, domain.DecideErasePatient).
			Then(eventsv1.PatientErased{
				PatientID: "p-1",
				ErasedAt:  now.Add(time.Minute),
				Reason:    "gdpr_request",
			}).
			ThenState(func(st domain.Patient) {
				if !st.Erased || st.FullName != "" || st.Email != "" || st.Phone != "" || st.DateOfBirth != "" {
					t.Fatalf("expected scrubbed erased state, got %+v", st)
				}
			})

		spec.Given(
			eventsv1.PatientRegistered{PatientID: "p-1", FullName: "Alice", Email: "a@b.com", Phone: "123", DateOfBirth: "1990-01-01", RegisteredAt: now},
			eventsv1.PatientErased{PatientID: "p-1", ErasedAt: now.Add(time.Minute), Reason: "gdpr_request"},
		).
			When("p-1", domain.ErasePatient{PatientID: "p-1", Reason: "gdpr_request", ErasedAt: now.Add(2 * time.Minute)}, domain.DecideErasePatient).
			ThenNoEvents()
	})
}
