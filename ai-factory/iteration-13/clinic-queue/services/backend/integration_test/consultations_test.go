//go:build integration

package integration_test

import (
	"testing"
	"uuid"

	"eventsalsa.dev/cqrs/command"

	concommands "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	concommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v2"
	reccommands "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	reccommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func TestConsultationsScenarios(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	t.Run("consultation-start-notes-complete", func(t *testing.T) {
		slug := "consultation-start-notes-complete"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Consult Happy", Email: uniqueEmail("ch"), Phone: "+1-555-0200", DateOfBirth: "1985-01-10", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-10", CalledAt: tsNow(),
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
			ConsultationId: eid, ClinicalNotes: "Routine exam normal", OutcomeCode: strPtr("completed"), OutcomeSummary: strPtr("Healthy"), RecordedAt: tsNow(),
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

	t.Run("consultation-guard-rejections", func(t *testing.T) {
		slug := "consultation-guard-rejections"
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		missing := uuid.New().String()

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: missing, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected start rejection, got %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.RecordConsultationNotes{
			ConsultationId: missing, ClinicalNotes: "x", RecordedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected notes rejection, got %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &concommands.CompleteConsultation{
			ConsultationId: missing, OutcomeCode: strPtr("completed"), CompletedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected complete rejection, got %v", err)
		}
	})

	t.Run("consultation-aborted-on-queue-no-show", func(t *testing.T) {
		slug := "consultation-aborted-on-queue-no-show"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Abort User", Email: uniqueEmail("ab"), Phone: "+1-555-0201", DateOfBirth: "1986-02-20", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-11", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")

		if err := env.cmdBus.Dispatch(cliCtx, &reccommands.RecordNoShow{
			QueueId: qid, EntryId: eid, MarkedAt: tsNow(),
		}); err != nil {
			t.Fatalf("no-show: %v", err)
		}
		waitForConsultationStatus(t, eid, "aborted")

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: eid, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected start rejected on aborted consultation, got %v", err)
		}
	})

	t.Run("consultation-notes-rejected-after-erasure", func(t *testing.T) {
		slug := "consultation-notes-rejected-after-erasure"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		poCtx := actorCtx(slug, auth.RolePrivacyOfficer, "po-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Notes Erase", Email: uniqueEmail("ne"), Phone: "+1-555-0202", DateOfBirth: "1987-03-30", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-12", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: eid, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); err != nil {
			t.Fatalf("start: %v", err)
		}
		if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
			PatientId: pid, Reason: "gdpr", ErasedAt: tsNow(),
		}); err != nil {
			t.Fatalf("erase: %v", err)
		}
		waitForPatientErasedInConsultations(t, pid)

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.RecordConsultationNotes{
			ConsultationId: eid, ClinicalNotes: "too late", RecordedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected notes rejected after erasure, got %v", err)
		}
	})

	t.Run("consultation-referred-with-specialist-notes", func(t *testing.T) {
		slug := "consultation-referred-with-specialist-notes"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Referred Patient", Email: uniqueEmail("ref"), Phone: "+1-555-0209", DateOfBirth: "1984-04-04", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)

		if err := env.cmdBus.Dispatch(recCtx, &reccommandsv2.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommandsv2.EscalateQueueEntryPriority{
			QueueId: qid, EntryId: eid, NewPriority: "urgent", Reason: "syncope", EscalatedAt: tsNow(),
		}); err != nil {
			t.Fatalf("escalate: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-15", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")

		if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
			ConsultationId: eid, ClinicianId: "cli-1", StartedAt: tsNow(),
		}); err != nil {
			t.Fatalf("start: %v", err)
		}
		// Referred without specialty rejected.
		if err := env.cmdBus.Dispatch(cliCtx, &concommandsv2.CompleteConsultation{
			ConsultationId: eid, OutcomeCode: strPtr("referred"), CompletedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected missing referral_specialty rejection, got %v", err)
		}
		// Referred with specialty + notes succeeds and propagates metadata to reception.
		if err := env.cmdBus.Dispatch(cliCtx, &concommandsv2.CompleteConsultation{
			ConsultationId: eid, OutcomeCode: strPtr("referred"), ReferralSpecialty: strPtr("Cardiology"), ReferralNotes: strPtr("Confidential echo note"), CompletedAt: tsNow(),
		}); err != nil {
			t.Fatalf("complete referred: %v", err)
		}
		waitForQueueEntryStatus(t, qid, eid, "completed")
	})
}
