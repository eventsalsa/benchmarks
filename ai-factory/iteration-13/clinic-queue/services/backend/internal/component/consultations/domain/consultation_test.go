package domain_test

import (
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
)

func TestConsultationRules(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialConsultation, domain.EvolveConsultation)
	strPtr := func(s string) *string { return &s }

	openedV1 := eventsv1.ConsultationOpened{
		ConsultationID: "c-1",
		QueueID:        "q-1",
		EntryID:        "c-1",
		PatientID:      "p-1",
		TicketNumber:   "A-001",
		RoomCode:       "R-1",
		OpenedAt:       now,
	}
	openedV2 := eventsv2.ConsultationOpened{
		ConsultationID: "c-1",
		QueueID:        "q-1",
		EntryID:        "c-1",
		PatientID:      "p-1",
		TicketNumber:   "E-001",
		RoomCode:       "R-1",
		TriagePriority: strPtr("emergency"),
		OpenedAt:       now,
	}
	started := eventsv1.ConsultationStarted{
		ConsultationID: "c-1",
		PatientID:      "p-1",
		ClinicianID:    "doc-1",
		StartedAt:      now.Add(time.Minute),
	}

	t.Run("Rule4_OpenConsultation_V2_And_V1Compat_Idempotent", func(t *testing.T) {
		spec.Given().
			When("c-1", domain.OpenConsultation{
				ConsultationID: "c-1", QueueID: "q-1", EntryID: "c-1", PatientID: "p-1", TicketNumber: "E-001", RoomCode: "R-1",
				TriagePriority: strPtr("  EMERGENCY  "), OpenedAt: now,
			}, domain.DecideOpenConsultation).
			Then(openedV2)

		// Unset triage_priority remains nil (never synthesizing "normal").
		spec.Given().
			When("c-1", domain.OpenConsultation{
				ConsultationID: "c-1", QueueID: "q-1", EntryID: "c-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1",
				TriagePriority: nil, OpenedAt: now,
			}, domain.DecideOpenConsultation).
			Then(eventsv2.ConsultationOpened{
				ConsultationID: "c-1", QueueID: "q-1", EntryID: "c-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1",
				TriagePriority: nil, OpenedAt: now,
			})

		spec.Given(openedV1).
			When("c-1", domain.OpenConsultation{
				ConsultationID: "c-1", QueueID: "q-1", EntryID: "c-1", PatientID: "p-1", TicketNumber: "A-001", RoomCode: "R-1", OpenedAt: now.Add(time.Second),
			}, domain.DecideOpenConsultation).
			ThenNoEvents()

		spec.Given(openedV2).
			When("c-1", domain.OpenConsultation{
				ConsultationID: "c-1", QueueID: "q-1", EntryID: "c-1", PatientID: "p-1", TicketNumber: "E-001", RoomCode: "R-1", OpenedAt: now.Add(time.Second),
			}, domain.DecideOpenConsultation).
			ThenNoEvents()
	})

	t.Run("Rule5_AbortConsultation", func(t *testing.T) {
		spec.Given().
			When("c-missing", domain.AbortConsultation{ConsultationID: "c-missing", Reason: "no_show", AbortedAt: now}, domain.DecideAbortConsultation).
			ThenNoEvents()

		spec.Given(openedV1).
			When("c-1", domain.AbortConsultation{ConsultationID: "c-1", Reason: "no_show", AbortedAt: now.Add(time.Second)}, domain.DecideAbortConsultation).
			Then(eventsv1.ConsultationAborted{
				ConsultationID: "c-1", QueueID: "q-1", EntryID: "c-1", PatientID: "p-1", Reason: "no_show", AbortedAt: now.Add(time.Second),
			})

		spec.Given(openedV2, started).
			When("c-1", domain.AbortConsultation{ConsultationID: "c-1", Reason: "no_show", AbortedAt: now.Add(2 * time.Minute)}, domain.DecideAbortConsultation).
			ThenNoEvents()
	})

	t.Run("Rule6_StartConsultation", func(t *testing.T) {
		spec.Given().
			When("c-missing", domain.StartConsultation{ConsultationID: "c-missing", ClinicianID: "doc-1", StartedAt: now}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationNotFound)

		spec.Given(openedV1, started).
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "doc-2", StartedAt: now.Add(2 * time.Minute)}, domain.DecideStartConsultation).
			ThenErrorIs(domain.ErrConsultationNotPending)

		spec.Given(openedV1).
			When("c-1", domain.StartConsultation{ConsultationID: "c-1", ClinicianID: "doc-1", StartedAt: now.Add(time.Minute)}, domain.DecideStartConsultation).
			Then(started)
	})

	t.Run("Rule7_RecordConsultationNotes", func(t *testing.T) {
		spec.Given().
			When("c-missing", domain.RecordConsultationNotes{ConsultationID: "c-missing", ClinicalNotes: "hi", RecordedAt: now}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrConsultationNotFound)

		spec.Given(openedV1).
			When("c-1", domain.RecordConsultationNotes{ConsultationID: "c-1", ClinicalNotes: "hi", RecordedAt: now}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrConsultationNotInProgress)

		spec.Given(openedV1, started).
			When("c-1", domain.RecordConsultationNotes{ConsultationID: "c-1", ClinicalNotes: "hi", PatientErased: true, RecordedAt: now.Add(2 * time.Minute)}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrPatientErased)

		spec.Given(openedV1, started).
			When("c-1", domain.RecordConsultationNotes{ConsultationID: "c-1", ClinicalNotes: "  ", RecordedAt: now.Add(2 * time.Minute)}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrInvalidNotes)

		spec.Given(openedV1, started).
			When("c-1", domain.RecordConsultationNotes{ConsultationID: "c-1", ClinicalNotes: "ok", OutcomeCode: strPtr("bogus"), RecordedAt: now.Add(2 * time.Minute)}, domain.DecideRecordConsultationNotes).
			ThenErrorIs(domain.ErrInvalidNotes)

		spec.Given(openedV1, started).
			When("c-1", domain.RecordConsultationNotes{
				ConsultationID: "c-1",
				ClinicalNotes:  "Patient recovered well",
				OutcomeCode:    strPtr(domain.OutcomeReferred),
				OutcomeSummary: strPtr("Refer to specialist"),
				RecordedAt:     now.Add(2 * time.Minute),
			}, domain.DecideRecordConsultationNotes).
			Then(eventsv1.ConsultationNotesRecorded{
				ConsultationID: "c-1",
				PatientID:      "p-1",
				ClinicalNotes:  "Patient recovered well",
				OutcomeCode:    strPtr(domain.OutcomeReferred),
				OutcomeSummary: strPtr("Refer to specialist"),
				RecordedAt:     now.Add(2 * time.Minute),
			})
	})

	t.Run("Rule8_CompleteConsultation_V2_ReferralTracking", func(t *testing.T) {
		spec.Given().
			When("c-missing", domain.CompleteConsultation{ConsultationID: "c-missing", OutcomeCode: strPtr(domain.OutcomeCompleted), CompletedAt: now}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationNotFound)

		spec.Given(openedV1).
			When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", OutcomeCode: strPtr(domain.OutcomeCompleted), CompletedAt: now}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationNotInProgress)

		spec.Given(openedV1, started).
			When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", CompletedAt: now.Add(2 * time.Minute)}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrOutcomeRequired)

		// Referred without specialty or blank or >64 chars rejected.
		for _, specVal := range []*string{nil, strPtr("   "), strPtr(strings.Repeat("a", 65))} {
			spec.Given(openedV2, started).
				When("c-1", domain.CompleteConsultation{
					ConsultationID:    "c-1",
					OutcomeCode:       strPtr(domain.OutcomeReferred),
					ReferralSpecialty: specVal,
					CompletedAt:       now.Add(2 * time.Minute),
				}, domain.DecideCompleteConsultation).
				ThenErrorIs(domain.ErrReferralSpecialtyRequired)
		}

		// Non-referred outcome rejects referral_specialty or referral_notes.
		spec.Given(openedV2, started).
			When("c-1", domain.CompleteConsultation{
				ConsultationID:    "c-1",
				OutcomeCode:       strPtr(domain.OutcomeCompleted),
				ReferralSpecialty: strPtr("cardiology"),
				CompletedAt:       now.Add(2 * time.Minute),
			}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrReferralDetailsNotAllowed)

		spec.Given(openedV2, started).
			When("c-1", domain.CompleteConsultation{
				ConsultationID: "c-1",
				OutcomeCode:    strPtr(domain.OutcomeFollowUpRequired),
				ReferralNotes:  strPtr("secret clinical note"),
				CompletedAt:    now.Add(2 * time.Minute),
			}, domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrReferralDetailsNotAllowed)

		// Referred with valid specialty (normalized) and optional referral notes succeeds.
		spec.Given(openedV2, started).
			When("c-1", domain.CompleteConsultation{
				ConsultationID:    "c-1",
				OutcomeCode:       strPtr(domain.OutcomeReferred),
				ReferralSpecialty: strPtr("  Cardiology  "),
				ReferralNotes:     strPtr("  Urgent echo needed  "),
				CompletedAt:       now.Add(3 * time.Minute),
			}, domain.DecideCompleteConsultation).
			Then(eventsv2.ConsultationCompleted{
				ConsultationID:    "c-1",
				QueueID:           "q-1",
				EntryID:           "c-1",
				PatientID:         "p-1",
				OutcomeCode:       domain.OutcomeReferred,
				ReferralSpecialty: strPtr("cardiology"),
				ReferralNotes:     strPtr("Urgent echo needed"),
				CompletedAt:       now.Add(3 * time.Minute),
			})

		// Non-referred outcome from notes succeeds with nil referral fields.
		spec.Given(
			openedV1,
			started,
			eventsv1.ConsultationNotesRecorded{ConsultationID: "c-1", PatientID: "p-1", ClinicalNotes: "Done", OutcomeCode: strPtr(domain.OutcomeFollowUpRequired), RecordedAt: now.Add(2 * time.Minute)},
		).
			When("c-1", domain.CompleteConsultation{ConsultationID: "c-1", CompletedAt: now.Add(3 * time.Minute)}, domain.DecideCompleteConsultation).
			Then(eventsv2.ConsultationCompleted{
				ConsultationID: "c-1",
				QueueID:        "q-1",
				EntryID:        "c-1",
				PatientID:      "p-1",
				OutcomeCode:    domain.OutcomeFollowUpRequired,
				CompletedAt:    now.Add(3 * time.Minute),
			})
	})

	t.Run("Rule11_HistoricalV1Events_ReplayCleanly", func(t *testing.T) {
		st := domain.InitialConsultation("c-1")
		st = domain.EvolveConsultation(st, openedV1)
		st = domain.EvolveConsultation(st, started)
		st = domain.EvolveConsultation(st, eventsv1.ConsultationCompleted{
			ConsultationID: "c-1",
			QueueID:        "q-1",
			EntryID:        "c-1",
			PatientID:      "p-1",
			OutcomeCode:    domain.OutcomeCompleted,
			CompletedAt:    now.Add(3 * time.Minute),
		})
		if st.TriagePriority != "" || st.ReferralSpecialty != "" || st.ReferralNotes != "" {
			t.Fatalf("expected historical v1 replay to leave R2 fields unset, got %+v", st)
		}
		if st.Status != domain.StatusCompleted || st.OutcomeCode != domain.OutcomeCompleted {
			t.Fatalf("unexpected state after v1 replay: %+v", st)
		}
	})
}
