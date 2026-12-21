package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

const (
	registeredAt = "2026-01-01T10:00:00Z"
	updatedAt    = "2026-01-02T10:00:00Z"
	erasedAt     = "2026-01-03T10:00:00Z"
)

func patientSpec(t *testing.T) *spectest.Spec[domain.Patient, v1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialPatient, domain.EvolvePatient)
}

func registeredPatient() v1.PatientRegistered {
	return v1.PatientRegistered{
		PatientID:    "p-1",
		FullName:     "Ada Lovelace",
		ContactPhone: "+15550100",
		RegisteredAt: registeredAt,
	}
}

func TestPatientRegistrationRules(t *testing.T) {
	t.Run("Rule01_requires_identifiers_and_normalizes_contact_phone", func(t *testing.T) {
		spec := patientSpec(t)
		spec.When("p-1", domain.RegisterPatient{
			PatientID:    " p-1 ",
			FullName:     " Ada Lovelace ",
			ContactPhone: " +15550100 ",
			RegisteredAt: registeredAt,
		}, domain.DecideRegisterPatient).Then(v1.PatientRegistered{
			PatientID:    "p-1",
			FullName:     "Ada Lovelace",
			ContactPhone: "+15550100",
			RegisteredAt: registeredAt,
		})
		spec.When("", domain.RegisterPatient{FullName: "Ada", ContactPhone: "1", RegisteredAt: registeredAt}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrInvalidPatientDetails)
		spec.When("p-2", domain.RegisterPatient{PatientID: "p-2", FullName: "  ", ContactPhone: "1", RegisteredAt: registeredAt}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrInvalidPatientDetails)
		spec.When("p-3", domain.RegisterPatient{PatientID: "p-3", FullName: " Grace Hopper ", ContactPhone: "   ", RegisteredAt: registeredAt}, domain.DecideRegisterPatient).
			Then(v1.PatientRegistered{
				PatientID:    "p-3",
				FullName:     "Grace Hopper",
				ContactPhone: "",
				RegisteredAt: registeredAt,
			})
	})

	t.Run("Rule02_identical_registration_is_noop", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient()).When("p-1", domain.RegisterPatient{
			PatientID:    "p-1",
			FullName:     "Ada Lovelace",
			ContactPhone: "+15550100",
			RegisteredAt: updatedAt,
		}, domain.DecideRegisterPatient).ThenNoEvents()
	})

	t.Run("Rule03_duplicate_different_details_rejected", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient()).When("p-1", domain.RegisterPatient{
			PatientID:    "p-1",
			FullName:     "Ada Byron",
			ContactPhone: "+15550100",
			RegisteredAt: updatedAt,
		}, domain.DecideRegisterPatient).ThenErrorIs(domain.ErrPatientAlreadyRegistered)
	})

	t.Run("Rule04_registration_after_erasure_rejected", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient(), v1.PatientErased{PatientID: "p-1", ErasedAt: erasedAt}).
			When("p-1", domain.RegisterPatient{
				PatientID:    "p-1",
				FullName:     "Ada Lovelace",
				ContactPhone: "+15550100",
				RegisteredAt: updatedAt,
			}, domain.DecideRegisterPatient).ThenErrorIs(domain.ErrPatientErased)
	})

	t.Run("Rule05_update_requires_known_patient_and_phone", func(t *testing.T) {
		spec := patientSpec(t)
		spec.Given(registeredPatient()).When("p-1", domain.UpdatePatientContact{PatientID: "p-1", ContactPhone: " +15550101 ", UpdatedAt: updatedAt}, domain.DecideUpdatePatientContact).
			Then(v1.PatientContactUpdated{PatientID: "p-1", ContactPhone: "+15550101", UpdatedAt: updatedAt}).
			ThenState(func(state domain.Patient) {
				if state.ContactPhone != "+15550101" {
					t.Fatalf("expected normalized contact phone, got %q", state.ContactPhone)
				}
			})
		spec.Given(registeredPatient()).When("p-1", domain.UpdatePatientContact{PatientID: "p-1", ContactPhone: "   ", UpdatedAt: updatedAt}, domain.DecideUpdatePatientContact).
			ThenErrorIs(domain.ErrInvalidContactPhone)
	})

	t.Run("Rule06_repeating_contact_phone_is_noop", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient()).When("p-1", domain.UpdatePatientContact{PatientID: "p-1", ContactPhone: "+15550100", UpdatedAt: updatedAt}, domain.DecideUpdatePatientContact).
			ThenNoEvents()
	})

	t.Run("Rule07_update_unknown_patient_rejected", func(t *testing.T) {
		patientSpec(t).When("unknown", domain.UpdatePatientContact{PatientID: "unknown", ContactPhone: "+15550101", UpdatedAt: updatedAt}, domain.DecideUpdatePatientContact).
			ThenErrorIs(domain.ErrUnknownPatient)
	})

	t.Run("Rule08_update_erased_patient_rejected", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient(), v1.PatientErased{PatientID: "p-1", ErasedAt: erasedAt}).
			When("p-1", domain.UpdatePatientContact{PatientID: "p-1", ContactPhone: "+15550101", UpdatedAt: updatedAt}, domain.DecideUpdatePatientContact).
			ThenErrorIs(domain.ErrPatientErased)
	})

	t.Run("Rule09_erase_requires_known_stream", func(t *testing.T) {
		spec := patientSpec(t)
		spec.When("unknown", domain.ErasePatient{PatientID: "unknown", ErasedAt: erasedAt}, domain.DecideErasePatient).
			ThenErrorIs(domain.ErrUnknownPatient)
		spec.Given(registeredPatient()).When("p-1", domain.ErasePatient{PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideErasePatient).
			Then(v1.PatientErased{PatientID: "p-1", ErasedAt: erasedAt})
	})

	t.Run("Rule10_erasing_erased_patient_is_noop", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient(), v1.PatientErased{PatientID: "p-1", ErasedAt: erasedAt}).
			When("p-1", domain.ErasePatient{PatientID: "p-1", ErasedAt: updatedAt}, domain.DecideErasePatient).
			ThenNoEvents()
	})

	t.Run("Rule11_erasure_event_is_pii_free_and_scrubs_state", func(t *testing.T) {
		patientSpec(t).Given(registeredPatient()).
			When("p-1", domain.ErasePatient{PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideErasePatient).
			Then(v1.PatientErased{PatientID: "p-1", ErasedAt: erasedAt}).
			ThenState(func(state domain.Patient) {
				if state.FullName != "" || state.ContactPhone != "" {
					t.Fatalf("expected scrubbed PII, got name=%q phone=%q", state.FullName, state.ContactPhone)
				}
				if !state.Erased {
					t.Fatal("expected erased state")
				}
			})
	})

	t.Run("Rule12_replay_after_erasure_yields_zero_redacted_fields", func(t *testing.T) {
		patientSpec(t).Given(
			registeredPatient(),
			v1.PatientContactUpdated{PatientID: "p-1", ContactPhone: "+15550101", UpdatedAt: updatedAt},
			v1.PatientErased{PatientID: "p-1", ErasedAt: erasedAt},
		).When("p-1", domain.ErasePatient{PatientID: "p-1", ErasedAt: erasedAt}, domain.DecideErasePatient).
			ThenState(func(state domain.Patient) {
				if state.FullName != "" || state.ContactPhone != "" || !state.Erased {
					t.Fatalf("expected zero-redacted erased state, got %+v", state)
				}
			})
	})
}
