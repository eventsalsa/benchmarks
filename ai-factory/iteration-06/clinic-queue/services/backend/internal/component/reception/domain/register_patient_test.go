package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/reception/domain"
	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

func TestPatientRegistrationRule1RequiresAllFields(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	valid := domain.RegisterPatient{
		PatientID:    "11111111-1111-1111-1111-111111111111",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1 555 0100",
		RegisteredAt: fixedNow,
	}

	cases := []struct {
		name   string
		mutate func(*domain.RegisterPatient)
	}{
		{name: "empty patient_id", mutate: func(c *domain.RegisterPatient) { c.PatientID = "" }},
		{name: "empty full_name", mutate: func(c *domain.RegisterPatient) { c.FullName = "" }},
		{name: "empty email", mutate: func(c *domain.RegisterPatient) { c.Email = "" }},
		{name: "empty phone", mutate: func(c *domain.RegisterPatient) { c.Phone = "" }},
		{name: "whitespace patient_id", mutate: func(c *domain.RegisterPatient) { c.PatientID = " \t\n " }},
		{name: "whitespace full_name", mutate: func(c *domain.RegisterPatient) { c.FullName = "   " }},
		{name: "whitespace email", mutate: func(c *domain.RegisterPatient) { c.Email = " \t " }},
		{name: "whitespace phone", mutate: func(c *domain.RegisterPatient) { c.Phone = " \n " }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := valid
			tc.mutate(&cmd)
			spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
				When("p-1", cmd, domain.DecideRegisterPatient).
				ThenErrorIs(domain.ErrMissingPatientDetails)
		})
	}
}

func TestPatientRegistrationRule2RejectsDuplicateRegistration(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	registered := eventsv1.PatientRegistered{
		PatientID:    "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+15550100",
		RegisteredAt: fixedNow,
	}

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		Given(registered).
		When("p-1", domain.RegisterPatient{
			PatientID:    "p-1",
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+15550100",
			RegisteredAt: fixedNow.Add(time.Minute),
		}, domain.DecideRegisterPatient).
		ThenErrorIs(domain.ErrPatientAlreadyRegistered)
}

func TestPatientRegistrationRule4EmitsPlaintextPatientRegistered(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cmd := domain.RegisterPatient{
		PatientID:    "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+15550100",
		RegisteredAt: fixedNow,
	}

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		When("p-1", cmd, domain.DecideRegisterPatient).
		Then(eventsv1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+15550100",
			RegisteredAt: fixedNow,
		}).
		ThenState(func(state domain.Patient) {
			if !state.Registered || state.FullName != "Ada Lovelace" {
				t.Fatalf("unexpected patient state: %+v", state)
			}
		})
}
