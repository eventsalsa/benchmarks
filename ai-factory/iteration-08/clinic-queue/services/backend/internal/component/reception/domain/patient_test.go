package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

var patientTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func newPatientSpec(t *testing.T) *spectest.Spec[domain.PatientState, v1.Event] {
	t.Helper()
	return spectest.For[domain.PatientState, v1.Event](t, domain.InitialPatient, domain.EvolvePatient)
}

func TestRegisterPatient(t *testing.T) {
	spec := newPatientSpec(t)
	cmd := domain.RegisterPatient{
		PatientID:    "pat-1",
		FullName:     "Ada Lovelace",
		ContactInfo:  "Ada@Example.com",
		RegisteredAt: patientTime,
	}
	want := v1.PatientRegistered{
		PatientID:    "pat-1",
		FullName:     "Ada Lovelace",
		ContactInfo:  "Ada@Example.com",
		RegisteredAt: patientTime,
	}
	spec.When("pat-1", cmd, domain.DecideRegisterPatient).
		Then(want).
		ThenState(func(state domain.PatientState) {
			if !state.Registered || state.FullName != "Ada Lovelace" {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(want).
		When("pat-1", cmd, domain.DecideRegisterPatient).
		ThenNoEvents()

	erasedSpec := spec.Given(want, v1.PatientErased{PatientID: "pat-1", ErasedAt: patientTime})
	erasedSpec.When("pat-1", cmd, domain.DecideRegisterPatient).
		ThenErrorIs(domain.ErrPatientErased)
	erasedState := domain.EvolvePatient(domain.InitialPatient("pat-1"), want)
	erasedState = domain.EvolvePatient(erasedState, v1.PatientErased{PatientID: "pat-1", ErasedAt: patientTime})
	if !erasedState.Erased || erasedState.FullName != "" || erasedState.ContactInfo != "" {
		t.Fatalf("erased patient state must be redacted: %+v", erasedState)
	}
}

func TestUpdatePatientContact(t *testing.T) {
	spec := newPatientSpec(t)
	registered := v1.PatientRegistered{
		PatientID:    "pat-1",
		FullName:     "Ada Lovelace",
		ContactInfo:  "old@example.com",
		RegisteredAt: patientTime,
	}
	cmd := domain.UpdatePatientContact{PatientID: "pat-1", ContactInfo: "new@example.com", UpdatedAt: patientTime}
	spec.Given(registered).
		When("pat-1", cmd, domain.DecideUpdatePatientContact).
		Then(v1.PatientContactUpdated{PatientID: "pat-1", ContactInfo: "new@example.com", UpdatedAt: patientTime})

	sameCmd := domain.UpdatePatientContact{PatientID: "pat-1", ContactInfo: "old@example.com", UpdatedAt: patientTime}
	spec.Given(registered).
		When("pat-1", sameCmd, domain.DecideUpdatePatientContact).
		ThenNoEvents()

	spec.When("pat-1", cmd, domain.DecideUpdatePatientContact).
		ThenErrorIs(domain.ErrPatientNotFound)

	erased := spec.Given(registered, v1.PatientErased{PatientID: "pat-1", ErasedAt: patientTime})
	erased.When("pat-1", cmd, domain.DecideUpdatePatientContact).
		ThenErrorIs(domain.ErrPatientErased)
}

func TestErasePatient(t *testing.T) {
	spec := newPatientSpec(t)
	registered := v1.PatientRegistered{
		PatientID:    "pat-1",
		FullName:     "Ada Lovelace",
		ContactInfo:  "ada@example.com",
		RegisteredAt: patientTime,
	}
	cmd := domain.ErasePatient{PatientID: "pat-1", ErasedAt: patientTime}
	spec.Given(registered).
		When("pat-1", cmd, domain.DecideErasePatient).
		Then(v1.PatientErased{PatientID: "pat-1", ErasedAt: patientTime}).
		ThenState(func(state domain.PatientState) {
			if !state.Erased || state.FullName != "" || state.ContactInfo != "" {
				t.Fatalf("expected redacted erased state, got %+v", state)
			}
		})

	erased := v1.PatientErased{PatientID: "pat-1", ErasedAt: patientTime}
	spec.Given(registered, erased).
		When("pat-1", cmd, domain.DecideErasePatient).
		ThenNoEvents()

	spec.When("pat-1", cmd, domain.DecideErasePatient).
		ThenErrorIs(domain.ErrPatientNotFound)
}
