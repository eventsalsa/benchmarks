package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

func TestPatientRecordRules(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialPatientRecord, domain.EvolvePatientRecord)

	t.Run("Rule1_RecordPatientProfile_AndIdempotency", func(t *testing.T) {
		spec.Given().
			When("p-1", domain.RecordPatientProfile{
				PatientID:   "p-1",
				FullName:    "",
				DateOfBirth: "1990-01-01",
				RecordedAt:  now,
			}, domain.DecideRecordPatientProfile).
			ThenErrorIs(domain.ErrInvalidPatientProfile)

		spec.Given().
			When("p-1", domain.RecordPatientProfile{
				PatientID:   "p-1",
				FullName:    "Alice",
				DateOfBirth: "not-a-date",
				RecordedAt:  now,
			}, domain.DecideRecordPatientProfile).
			ThenErrorIs(domain.ErrInvalidPatientProfile)

		spec.Given().
			When("p-1", domain.RecordPatientProfile{
				PatientID:   "p-1",
				FullName:    "Alice Smith",
				DateOfBirth: "1990-05-14",
				RecordedAt:  now,
			}, domain.DecideRecordPatientProfile).
			Then(eventsv1.PatientProfileRecorded{
				PatientID:   "p-1",
				FullName:    "Alice Smith",
				DateOfBirth: "1990-05-14",
				RecordedAt:  now,
			})

		// Duplicate delivery is noop.
		spec.Given(eventsv1.PatientProfileRecorded{
			PatientID: "p-1", FullName: "Alice", DateOfBirth: "1990-05-14", RecordedAt: now,
		}).
			When("p-1", domain.RecordPatientProfile{
				PatientID: "p-1", FullName: "Alice", DateOfBirth: "1990-05-14", RecordedAt: now.Add(time.Minute),
			}, domain.DecideRecordPatientProfile).
			ThenNoEvents()

		// Delivery after erasure is noop.
		spec.Given(eventsv1.PatientDataErased{
			PatientID: "p-1", ErasedAt: now,
		}).
			When("p-1", domain.RecordPatientProfile{
				PatientID: "p-1", FullName: "Alice", DateOfBirth: "1990-05-14", RecordedAt: now.Add(time.Minute),
			}, domain.DecideRecordPatientProfile).
			ThenNoEvents()
	})

	t.Run("Rule3_ErasePatientData_AndIdempotency", func(t *testing.T) {
		spec.Given(eventsv1.PatientProfileRecorded{
			PatientID: "p-1", FullName: "Alice", DateOfBirth: "1990-05-14", RecordedAt: now,
		}).
			When("p-1", domain.ErasePatientData{PatientID: "p-1", ErasedAt: now.Add(time.Minute)}, domain.DecideErasePatientData).
			Then(eventsv1.PatientDataErased{PatientID: "p-1", ErasedAt: now.Add(time.Minute)}).
			ThenState(func(st domain.PatientRecord) {
				if !st.Erased || st.FullName != "" || st.DateOfBirth != "" {
					t.Fatalf("expected erased state, got %+v", st)
				}
			})

		spec.Given(eventsv1.PatientDataErased{PatientID: "p-1", ErasedAt: now}).
			When("p-1", domain.ErasePatientData{PatientID: "p-1", ErasedAt: now.Add(time.Minute)}, domain.DecideErasePatientData).
			ThenNoEvents()
	})
}
