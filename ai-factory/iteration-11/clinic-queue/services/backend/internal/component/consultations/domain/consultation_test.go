package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

func TestConsultationSpec(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cid := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	eid := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	pid := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	prepared := eventsv1.ConsultationPrepared{
		ConsultationID: cid,
		EntryID:        eid,
		PatientID:      pid,
		Room:           "Room 1",
		PreparedAt:     now,
	}
	started := eventsv1.ConsultationStarted{
		ConsultationID: cid,
		ClinicianID:    "dr-smith",
		StartedAt:      now.Add(time.Minute),
	}
	notes := eventsv1.ConsultationNotesRecorded{
		ConsultationID: cid,
		PatientID:      pid,
		Notes:          "Sensitive clinical note",
		Outcome:        "follow_up",
		RecordedAt:     now.Add(2 * time.Minute),
	}
	erased := eventsv1.ConsultationPatientDataErased{
		ConsultationID: cid,
		PatientID:      pid,
		ErasedAt:       now.Add(4 * time.Minute),
	}

	spec := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)

	t.Run("prepare is idempotent", func(t *testing.T) {
		spec.Given().
			When(cid.String(), domain.PrepareConsultationCmd{
				ConsultationID: cid,
				EntryID:        eid,
				PatientID:      pid,
				Room:           "Room 1",
				PreparedAt:     now,
			}, domain.DecidePrepareConsultation).
			Then(prepared)

		spec.Given(prepared).
			When(cid.String(), domain.PrepareConsultationCmd{
				ConsultationID: cid,
				EntryID:        eid,
				PatientID:      pid,
				Room:           "Room 1",
				PreparedAt:     now.Add(time.Second),
			}, domain.DecidePrepareConsultation).
			ThenNoEvents()
	})

	t.Run("cannot complete before starting", func(t *testing.T) {
		spec.Given(prepared).
			When(cid.String(), domain.CompleteConsultationCmd{
				ConsultationID: cid,
				Outcome:        "resolved",
				CompletedAt:    now.Add(time.Minute),
			}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationNotInProgress)
	})

	t.Run("complete requires outcome", func(t *testing.T) {
		spec.Given(prepared, started).
			When(cid.String(), domain.CompleteConsultationCmd{
				ConsultationID: cid,
				Outcome:        "",
				CompletedAt:    now.Add(2 * time.Minute),
			}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrOutcomeRequired)
	})

	t.Run("record notes and complete", func(t *testing.T) {
		spec.Given(prepared, started).
			When(cid.String(), domain.RecordConsultationNotesCmd{
				ConsultationID: cid,
				Notes:          "Sensitive clinical note",
				Outcome:        "follow_up",
				RecordedAt:     now.Add(2 * time.Minute),
			}, domain.DecideRecordConsultationNotes).
			Then(notes)

		spec.Given(prepared, started, notes).
			When(cid.String(), domain.CompleteConsultationCmd{
				ConsultationID: cid,
				CompletedAt:    now.Add(3 * time.Minute),
			}, domain.DecideCompleteConsultation).
			Then(eventsv1.ConsultationCompleted{
				ConsultationID: cid,
				EntryID:        eid,
				PatientID:      pid,
				Outcome:        "follow_up",
				CompletedAt:    now.Add(3 * time.Minute),
			})
	})

	t.Run("erasure is idempotent and rejects future notes", func(t *testing.T) {
		spec.Given(prepared, started, notes).
			When(cid.String(), domain.EraseConsultationPatientDataCmd{
				ConsultationID: cid,
				ErasedAt:       now.Add(4 * time.Minute),
			}, domain.DecideEraseConsultationPatientData).
			Then(erased)

		spec.Given(prepared, started, notes, erased).
			When(cid.String(), domain.EraseConsultationPatientDataCmd{
				ConsultationID: cid,
				ErasedAt:       now.Add(5 * time.Minute),
			}, domain.DecideEraseConsultationPatientData).
			ThenNoEvents()

		spec.Given(prepared, started, notes, erased).
			When(cid.String(), domain.RecordConsultationNotesCmd{
				ConsultationID: cid,
				Notes:          "should fail",
				RecordedAt:     now.Add(5 * time.Minute),
			}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrPatientDataErased)
	})
}
