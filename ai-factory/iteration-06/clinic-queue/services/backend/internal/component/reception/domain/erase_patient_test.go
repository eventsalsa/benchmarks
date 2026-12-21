package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/reception/domain"
	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

func TestPatientErasureRule1RejectsUnknownPatient(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cmd := domain.ErasePatient{
		PatientID: "p-unknown",
		ErasedAt:  fixedNow,
	}

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		When("p-unknown", cmd, domain.DecideErasePatient).
		ThenErrorIs(domain.ErrPatientNotFound)

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		When("", domain.ErasePatient{ErasedAt: fixedNow}, domain.DecideErasePatient).
		ThenErrorIs(domain.ErrPatientNotFound)
}

func TestPatientErasureRule2AlreadyErasedIsNoop(t *testing.T) {
	t.Parallel()

	registeredAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	erasedAt := registeredAt.Add(time.Hour)
	registered := eventsv1.PatientRegistered{
		PatientID:    "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+15550100",
		RegisteredAt: registeredAt,
	}
	erased := eventsv1.PatientErased{
		PatientID: "p-1",
		ErasedAt:  erasedAt,
	}

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		Given(registered, erased).
		When("p-1", domain.ErasePatient{
			PatientID: "p-1",
			ErasedAt:  erasedAt.Add(time.Minute),
		}, domain.DecideErasePatient).
		ThenNoEvents()
}

func TestPatientErasureRule3EmitsOnlyIdentifierAndTimestamp(t *testing.T) {
	t.Parallel()

	registeredAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	erasedAt := registeredAt.Add(2 * time.Hour)
	registered := eventsv1.PatientRegistered{
		PatientID:    "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+15550100",
		RegisteredAt: registeredAt,
	}

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		Given(registered).
		When("p-1", domain.ErasePatient{
			PatientID: "p-1",
			ErasedAt:  erasedAt,
		}, domain.DecideErasePatient).
		Then(eventsv1.PatientErased{
			PatientID: "p-1",
			ErasedAt:  erasedAt,
		}).
		ThenState(func(state domain.Patient) {
			if !state.Erased || !state.ErasedAt.Equal(erasedAt) {
				t.Fatalf("unexpected erased patient state: %+v", state)
			}
			if state.FullName != "" || state.Email != "" || state.Phone != "" {
				t.Fatalf("erased state retained PII: %+v", state)
			}
		})
}

func TestPatientErasureAllowsRegistrationAttemptToHitKeyTombstone(t *testing.T) {
	t.Parallel()

	registeredAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	registered := eventsv1.PatientRegistered{
		PatientID:    "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+15550100",
		RegisteredAt: registeredAt,
	}
	erased := eventsv1.PatientErased{
		PatientID: "p-1",
		ErasedAt:  registeredAt.Add(time.Hour),
	}

	spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
		Given(registered, erased).
		When("p-1", domain.RegisterPatient{
			PatientID:    "p-1",
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+15550100",
			RegisteredAt: registeredAt.Add(2 * time.Hour),
		}, domain.DecideRegisterPatient).
		Then(eventsv1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+15550100",
			RegisteredAt: registeredAt.Add(2 * time.Hour),
		})
}
