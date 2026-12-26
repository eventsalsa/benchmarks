package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/clinic-queue/backend/internal/component/consultation/domain"
	v1 "github.com/clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

func TestConsultation(t *testing.T) {
	cid := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	eid := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	otherEID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	pid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	now := time.Date(2026, 12, 26, 10, 15, 0, 0, time.UTC)

	opened := v1.ConsultationOpened{
		ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Fever", OpenedAt: now,
	}
	recorded := v1.ConsultationRecorded{
		ConsultationID: cid, EntryID: eid, PatientID: pid, ClinicianID: "dr-house",
		ClinicalNotes: "Mild viral symptoms", DiagnosisSummary: "Viral upper respiratory infection", RecordedAt: now,
	}
	erased := v1.ConsultationDataErased{ConsultationID: cid, PatientID: pid, Reason: "gdpr", ErasedAt: now}

	t.Run("open happy path", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			When(cid.String(), domain.OpenConsultationCommand{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Fever", OpenedAt: now,
			}, domain.DecideOpenConsultation).
			Then(opened)
	})

	t.Run("open invalid empty room", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			When(cid.String(), domain.OpenConsultationCommand{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "  ", TriageReason: "Fever", OpenedAt: now,
			}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrInvalidConsultation)
	})

	t.Run("open invalid nil identifiers", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			When(cid.String(), domain.OpenConsultationCommand{Room: "Room 1"}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrInvalidConsultation)
	})

	t.Run("open duplicate same entry idempotent noop", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened).
			When(cid.String(), domain.OpenConsultationCommand{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Fever", OpenedAt: now,
			}, domain.DecideOpenConsultation).
			Then()
	})

	t.Run("open duplicate different entry rejected", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened).
			When(cid.String(), domain.OpenConsultationCommand{
				ConsultationID: cid, EntryID: otherEID, PatientID: pid, Room: "Room 1", TriageReason: "Fever", OpenedAt: now,
			}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrConsultationExists)
	})

	t.Run("open on erased consultation rejected", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened, erased).
			When(cid.String(), domain.OpenConsultationCommand{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Fever", OpenedAt: now,
			}, domain.DecideOpenConsultation).
			ThenErrorIs(domain.ErrPatientErased)
	})

	t.Run("record before open rejected", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			When(cid.String(), domain.RecordConsultationCommand{
				ConsultationID: cid, ClinicianID: "dr-house", ClinicalNotes: "notes", DiagnosisSummary: "diagnosis", RecordedAt: now,
			}, domain.DecideRecordConsultation).
			ThenErrorIs(domain.ErrConsultationNotFound)
	})

	for _, tc := range []struct {
		name string
		cmd  domain.RecordConsultationCommand
	}{
		{"empty clinician", domain.RecordConsultationCommand{ConsultationID: cid, ClinicianID: " ", ClinicalNotes: "n", DiagnosisSummary: "d", RecordedAt: now}},
		{"empty notes", domain.RecordConsultationCommand{ConsultationID: cid, ClinicianID: "dr", ClinicalNotes: " ", DiagnosisSummary: "d", RecordedAt: now}},
		{"empty diagnosis", domain.RecordConsultationCommand{ConsultationID: cid, ClinicianID: "dr", ClinicalNotes: "n", DiagnosisSummary: " ", RecordedAt: now}},
	} {
		t.Run("record invalid "+tc.name, func(t *testing.T) {
			spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
				Given(opened).
				When(cid.String(), tc.cmd, domain.DecideRecordConsultation).
				ThenErrorIs(domain.ErrInvalidNotes)
		})
	}

	t.Run("record happy path", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened).
			When(cid.String(), domain.RecordConsultationCommand{
				ConsultationID: cid, ClinicianID: "dr-house",
				ClinicalNotes: "Mild viral symptoms", DiagnosisSummary: "Viral upper respiratory infection", RecordedAt: now,
			}, domain.DecideRecordConsultation).
			Then(recorded)
	})

	t.Run("record already recorded rejected", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened, recorded).
			When(cid.String(), domain.RecordConsultationCommand{
				ConsultationID: cid, ClinicianID: "dr-house", ClinicalNotes: "notes", DiagnosisSummary: "diagnosis", RecordedAt: now,
			}, domain.DecideRecordConsultation).
			ThenErrorIs(domain.ErrAlreadyRecorded)
	})

	t.Run("record after erasure rejected", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened, erased).
			When(cid.String(), domain.RecordConsultationCommand{
				ConsultationID: cid, ClinicianID: "dr-house", ClinicalNotes: "notes", DiagnosisSummary: "diagnosis", RecordedAt: now,
			}, domain.DecideRecordConsultation).
			ThenErrorIs(domain.ErrPatientErased)
	})

	t.Run("erase unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			When(cid.String(), domain.EraseConsultationDataCommand{ConsultationID: cid, Reason: "gdpr", ErasedAt: now}, domain.DecideEraseConsultationData).
			ThenErrorIs(domain.ErrConsultationNotFound)
	})

	t.Run("erase idempotent noop", func(t *testing.T) {
		spectest.For(t, domain.ConsultationInitial, domain.ConsultationEvolve).
			Given(opened, recorded, erased).
			When(cid.String(), domain.EraseConsultationDataCommand{ConsultationID: cid, Reason: "gdpr", ErasedAt: now}, domain.DecideEraseConsultationData).
			Then()
	})
}
