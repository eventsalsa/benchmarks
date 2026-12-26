package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

func TestTicketEligibilityRules(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	ticketID := uuid.New()
	tid := ticketID.String()
	patientID := uuid.New()

	t.Run("rule 1: record called ticket and idempotent replay", func(t *testing.T) {
		spectest.For(t, domain.InitialTicketEligibility, domain.EvolveTicketEligibility).
			Given().
			When(tid, domain.RecordCalledTicket{
				TicketID: ticketID, PatientID: patientID, QueueDate: "2026-12-26", CalledAt: now,
			}, domain.DecideRecordCalledTicket).
			Then(eventsv1.CalledTicketRecorded{
				TicketID: ticketID, PatientID: patientID, QueueDate: "2026-12-26", CalledAt: now,
			})

		spectest.For(t, domain.InitialTicketEligibility, domain.EvolveTicketEligibility).
			Given(eventsv1.CalledTicketRecorded{
				TicketID: ticketID, PatientID: patientID, QueueDate: "2026-12-26", CalledAt: now,
			}).
			When(tid, domain.RecordCalledTicket{
				TicketID: ticketID, PatientID: patientID, QueueDate: "2026-12-26", CalledAt: now.Add(time.Minute),
			}, domain.DecideRecordCalledTicket).
			Then()
	})
}

func TestConsultationRules(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	cID := uuid.New()
	cid := cID.String()
	tID := uuid.New()
	pID := uuid.New()
	clID := uuid.New()

	started := eventsv1.ConsultationStarted{
		ConsultationID: cID, TicketID: tID, PatientID: pID, ClinicianID: clID, StartedAt: now,
	}

	t.Run("rule 2: start consultation invariants", func(t *testing.T) {
		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given().
			When(cid, domain.StartConsultation{
				ConsultationID: cID, TicketID: tID, PatientID: pID, ClinicianID: clID,
				StartedAt: now, TicketCalled: false,
			}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrTicketNotCalled)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given().
			When(cid, domain.StartConsultation{
				ConsultationID: cID, TicketID: tID, PatientID: pID, ClinicianID: clID,
				StartedAt: now, TicketCalled: true, PatientErased: true,
			}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrPatientErased)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started).
			When(cid, domain.StartConsultation{
				ConsultationID: cID, TicketID: tID, PatientID: pID, ClinicianID: clID,
				StartedAt: now, TicketCalled: true,
			}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationAlreadyStarted)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given().
			When(cid, domain.StartConsultation{
				ConsultationID: cID, TicketID: tID, PatientID: pID, ClinicianID: clID,
				StartedAt: now, TicketCalled: true,
			}, domain.DecideStartConsultation).
			Then(started)
	})

	t.Run("rule 3: record notes invariants", func(t *testing.T) {
		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started).
			When(cid, domain.RecordConsultationNotes{
				ConsultationID: cID, Notes: "   ", RecordedAt: now.Add(time.Minute),
			}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrEmptyNotes)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started, eventsv1.ConsultationPatientDataErased{ConsultationID: cID, PatientID: pID, ErasedAt: now.Add(time.Minute)}).
			When(cid, domain.RecordConsultationNotes{
				ConsultationID: cID, Notes: "follow up", RecordedAt: now.Add(2 * time.Minute),
			}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrPatientErased)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started).
			When(cid, domain.RecordConsultationNotes{
				ConsultationID: cID, Notes: "patient reports mild cough", RecordedAt: now.Add(time.Minute),
			}, domain.DecideRecordConsultationNotes).
			Then(eventsv1.ConsultationNotesRecorded{
				ConsultationID: cID, PatientID: pID, Notes: "patient reports mild cough", RecordedAt: now.Add(time.Minute),
			})
	})

	t.Run("rule 4 & 5: record outcome and complete invariants", func(t *testing.T) {
		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started).
			When(cid, domain.CompleteConsultation{
				ConsultationID: cID, CompletedAt: now.Add(time.Minute),
			}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrOutcomeNotRecorded)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started).
			When(cid, domain.RecordConsultationOutcome{
				ConsultationID: cID, OutcomeCode: "", Summary: "ok", RecordedAt: now.Add(time.Minute),
			}, domain.DecideRecordConsultationOutcome).
			ThenErrorIs(domain.ErrInvalidOutcome)

		outcome := eventsv1.ConsultationOutcomeRecorded{
			ConsultationID: cID, PatientID: pID, OutcomeCode: "RESOLVED", Summary: "Prescribed rest", RecordedAt: now.Add(time.Minute),
		}
		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started, outcome).
			When(cid, domain.CompleteConsultation{
				ConsultationID: cID, CompletedAt: now.Add(2 * time.Minute),
			}, domain.DecideCompleteConsultation).
			Then(eventsv1.ConsultationCompleted{
				ConsultationID: cID, PatientID: pID, CompletedAt: now.Add(2 * time.Minute),
			})
	})

	t.Run("rule 6-9: erasure sync policy and idempotent erasure", func(t *testing.T) {
		erasedAt := now.Add(3 * time.Minute)
		cmds := domain.PatientErasurePolicy(domain.PatientErasedNotice{
			PatientID: pID, ErasedAt: erasedAt,
		}, []uuid.UUID{cID})
		if len(cmds) != 1 || cmds[0].ConsultationID != cID {
			t.Fatalf("expected 1 erase command, got %+v", cmds)
		}

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given().
			When(cid, domain.EraseConsultationPatientData{
				ConsultationID: cID, ErasedAt: erasedAt,
			}, domain.DecideEraseConsultationPatientData).
			ThenErrorIs(domain.ErrConsultationNotFound)

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started, eventsv1.ConsultationNotesRecorded{ConsultationID: cID, PatientID: pID, Notes: "secret", RecordedAt: now.Add(time.Minute)}).
			When(cid, domain.EraseConsultationPatientData{
				ConsultationID: cID, ErasedAt: erasedAt,
			}, domain.DecideEraseConsultationPatientData).
			Then(eventsv1.ConsultationPatientDataErased{
				ConsultationID: cID, PatientID: pID, ErasedAt: erasedAt,
			})

		spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation).
			Given(started, eventsv1.ConsultationPatientDataErased{ConsultationID: cID, PatientID: pID, ErasedAt: erasedAt}).
			When(cid, domain.EraseConsultationPatientData{
				ConsultationID: cID, ErasedAt: erasedAt.Add(time.Minute),
			}, domain.DecideEraseConsultationPatientData).
			Then()
	})
}
