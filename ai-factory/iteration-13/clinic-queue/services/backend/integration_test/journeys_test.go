//go:build integration

package integration_test

import (
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	concommands "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	concommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v2"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	reccommands "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	reccommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func TestJourneyScenarios(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	t.Run("happy-clinic-visit-via-kiosk", func(t *testing.T) {
		slug := "happy-clinic-visit-via-kiosk"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		kioskCtx := actorCtx(slug, auth.RoleKiosk, "kiosk-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		pid := uuid.New().String()
		cid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()
		secret := "journey-kiosk-secret"

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Journey Patient", Email: uniqueEmail("jp"), Phone: "+1-555-0300", DateOfBirth: "1989-07-07", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.IssueKioskCredential{
			CredentialId: cid, PatientId: pid, Secret: secret, ExpiresAt: timestamppb.New(time.Now().UTC().Add(time.Hour)), IssuedAt: tsNow(),
		}); err != nil {
			t.Fatalf("issue: %v", err)
		}
		outCtx, out := recpublic.WithVerifyOutcome(kioskCtx)
		if err := env.cmdBus.Dispatch(outCtx, &reccommands.VerifyKioskCredential{
			CredentialId: cid, Secret: secret, VerifiedAt: tsNow(),
		}); err != nil || !out.Matched {
			t.Fatalf("verify: err=%v matched=%v", err, out.Matched)
		}
		if err := env.cmdBus.Dispatch(kioskCtx, &reccommandsv2.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(), InitiatedByKiosk: true,
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-20", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: eid, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); err != nil {
			t.Fatalf("start: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.RecordConsultationNotes{
			ConsultationId: eid, ClinicalNotes: "Prescribed rest", OutcomeCode: strPtr("completed"), OutcomeSummary: strPtr("OK"), RecordedAt: tsNow(),
		}); err != nil {
			t.Fatalf("notes: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.CompleteConsultation{
			ConsultationId: eid, CompletedAt: tsNow(),
		}); err != nil {
			t.Fatalf("complete: %v", err)
		}
		waitForQueueEntryStatus(t, qid, eid, "completed")
	})

	t.Run("cross-context-gdpr-erasure", func(t *testing.T) {
		slug := "cross-context-gdpr-erasure"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		poCtx := actorCtx(slug, auth.RolePrivacyOfficer, "po-1")
		pid := uuid.New().String()
		cid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Erasure Journey", Email: uniqueEmail("ej"), Phone: "+1-555-0301", DateOfBirth: "1991-08-08", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.IssueKioskCredential{
			CredentialId: cid, PatientId: pid, Secret: "ej-secret", ExpiresAt: timestamppb.New(time.Now().UTC().Add(time.Hour)), IssuedAt: tsNow(),
		}); err != nil {
			t.Fatalf("issue: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-21", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: eid, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); err != nil {
			t.Fatalf("start: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.RecordConsultationNotes{
			ConsultationId: eid, ClinicalNotes: "Sensitive note", OutcomeCode: strPtr("follow_up_required"), OutcomeSummary: strPtr("Check back"), RecordedAt: tsNow(),
		}); err != nil {
			t.Fatalf("notes: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.CompleteConsultation{
			ConsultationId: eid, CompletedAt: tsNow(),
		}); err != nil {
			t.Fatalf("complete: %v", err)
		}
		waitForQueueEntryStatus(t, qid, eid, "completed")

		if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
			PatientId: pid, Reason: "gdpr_subject_request", ErasedAt: tsNow(),
		}); err != nil {
			t.Fatalf("erase: %v", err)
		}
		waitForKioskCredStatus(t, pid, cid, "revoked")
		waitForPatientErasedInConsultations(t, pid)
	})

	t.Run("emergency-triage-referral-and-erasure", func(t *testing.T) {
		slug := "emergency-triage-referral-and-erasure"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		poCtx := actorCtx(slug, auth.RolePrivacyOfficer, "po-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Emergency Referral", Email: uniqueEmail("emref"), Phone: "+1-555-0309", DateOfBirth: "1982-02-02", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommandsv2.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &reccommandsv2.EscalateQueueEntryPriority{
			QueueId: qid, EntryId: eid, NewPriority: "emergency", Reason: "acute dyspnea", EscalatedAt: tsNow(),
		}); err != nil {
			t.Fatalf("escalate: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "ER-2", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: eid, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); err != nil {
			t.Fatalf("start: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.RecordConsultationNotes{
			ConsultationId: eid, ClinicalNotes: "Acute findings", RecordedAt: tsNow(),
		}); err != nil {
			t.Fatalf("notes: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommandsv2.CompleteConsultation{
			ConsultationId: eid, OutcomeCode: strPtr("referred"), ReferralSpecialty: strPtr("pulmonology"), ReferralNotes: strPtr("Urgent CT follow-up"), CompletedAt: tsNow(),
		}); err != nil {
			t.Fatalf("complete referred: %v", err)
		}
		waitForQueueEntryStatus(t, qid, eid, "completed")

		if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
			PatientId: pid, Reason: "gdpr_erasure", ErasedAt: tsNow(),
		}); err != nil {
			t.Fatalf("erase: %v", err)
		}
		waitForPatientErasedInConsultations(t, pid)
	})
}
