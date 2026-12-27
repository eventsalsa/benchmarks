//go:build integration

package integration_test

import (
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	reccommands "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	reccommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func TestReceptionScenarios(t *testing.T) {
	t.Run("patient-registration-and-duplicate-rejection", func(t *testing.T) {
		slug := "patient-registration-and-duplicate-rejection"
		ctx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		email := uniqueEmail("dup")
		p1 := uuid.New().String()
		p2 := uuid.New().String()

		if err := env.cmdBus.Dispatch(ctx, &reccommands.RegisterPatient{
			PatientId: p1, FullName: "Alice Dup", Email: email, Phone: "+1-555-0100", DateOfBirth: "1990-01-01", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("first register failed: %v", err)
		}
		waitForPatientProfile(t, p1)
		err := env.cmdBus.Dispatch(ctx, &reccommands.RegisterPatient{
			PatientId: p2, FullName: "Bob Dup", Email: "  " + email + " ", Phone: "+1-555-0101", DateOfBirth: "1991-02-02", RegisteredAt: tsNow(),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected duplicate rejection, got %v", err)
		}
	})

	t.Run("patient-registration-invalid-details", func(t *testing.T) {
		slug := "patient-registration-invalid-details"
		ctx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		err := env.cmdBus.Dispatch(ctx, &reccommands.RegisterPatient{
			PatientId: uuid.New().String(), FullName: "", Email: "bad", Phone: "", DateOfBirth: "2099-01-01", RegisteredAt: tsNow(),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected invalid details rejection, got %v", err)
		}
	})

	t.Run("queue-check-in-call-cancel-and-no-show", func(t *testing.T) {
		slug := "queue-check-in-call-cancel-and-no-show"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Queue User", Email: uniqueEmail("q1"), Phone: "+1-555-0102", DateOfBirth: "1990-05-05", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: uuid.New().String(), PatientId: pid, Priority: "urgent", CheckedInAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected duplicate check-in rejection, got %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-1", CalledAt: tsNow(),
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
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "R-1", CalledAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected empty queue rejection, got %v", err)
		}
	})

	t.Run("queue-check-in-and-cancel", func(t *testing.T) {
		slug := "queue-check-in-and-cancel"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Cancel User", Email: uniqueEmail("q2"), Phone: "+1-555-0103", DateOfBirth: "1990-06-06", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CancelQueueEntry{
			QueueId: qid, EntryId: eid, Reason: "left", CancelledAt: tsNow(),
		}); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CancelQueueEntry{
			QueueId: qid, EntryId: eid, Reason: "again", CancelledAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected second cancel rejection, got %v", err)
		}
	})

	t.Run("kiosk-check-in-and-cancel", func(t *testing.T) {
		slug := "kiosk-check-in-and-cancel"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		kioskCtx := actorCtx(slug, auth.RoleKiosk, "kiosk-1")
		pid := uuid.New().String()
		cid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()
		secret := "secret-kiosk-pass-1"

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Kiosk User", Email: uniqueEmail("k1"), Phone: "+1-555-0104", DateOfBirth: "1992-01-01", RegisteredAt: tsNow(),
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
			t.Fatalf("verify failed: err=%v matched=%v", err, out.Matched)
		}
		if err := env.cmdBus.Dispatch(kioskCtx, &reccommands.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); err != nil {
			t.Fatalf("kiosk check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(kioskCtx, &reccommands.CancelQueueEntry{
			QueueId: qid, EntryId: eid, Reason: "changed_mind", CancelledAt: tsNow(),
		}); err != nil {
			t.Fatalf("kiosk cancel: %v", err)
		}
	})

	t.Run("receptionist-records-no-show", func(t *testing.T) {
		slug := "receptionist-records-no-show"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "NoShow User", Email: uniqueEmail("ns"), Phone: "+1-555-0105", DateOfBirth: "1993-03-03", RegisteredAt: tsNow(),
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
			QueueId: qid, RoomCode: "R-2", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RecordNoShow{
			QueueId: qid, EntryId: eid, MarkedAt: tsNow(),
		}); err != nil {
			t.Fatalf("record no-show: %v", err)
		}
		waitForConsultationStatus(t, eid, "aborted")
	})

	t.Run("kiosk-credential-verify-and-lockout", func(t *testing.T) {
		slug := "kiosk-credential-verify-and-lockout"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		kioskCtx := actorCtx(slug, auth.RoleKiosk, "kiosk-1")
		untracedKiosk := actorCtx("", auth.RoleKiosk, "kiosk-1")
		pid := uuid.New().String()
		cid := uuid.New().String()
		secret := "good-secret-lockout"

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Lockout User", Email: uniqueEmail("lk"), Phone: "+1-555-0106", DateOfBirth: "1994-04-04", RegisteredAt: tsNow(),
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
			t.Fatalf("verify valid failed: %v", err)
		}
		// Attempts 1..4 run untraced so the 5th attempt maps 1:1 to the lockout policy step in the .choreo scenario.
		for i := 0; i < 4; i++ {
			if err := env.cmdBus.Dispatch(untracedKiosk, &reccommands.VerifyKioskCredential{
				CredentialId: cid, Secret: "wrong", VerifiedAt: tsNow(),
			}); err != nil {
				t.Fatalf("wrong attempt %d: %v", i+1, err)
			}
		}
		// Attempt 5 reaches lockout threshold (traced) -> triggers KioskCredentialLockoutPolicy -> RevokeKioskCredential.
		if err := env.cmdBus.Dispatch(kioskCtx, &reccommands.VerifyKioskCredential{
			CredentialId: cid, Secret: "wrong", VerifiedAt: tsNow(),
		}); err != nil {
			t.Fatalf("wrong attempt 5: %v", err)
		}
		waitForKioskCredStatus(t, pid, cid, "revoked")
		if err := env.cmdBus.Dispatch(kioskCtx, &reccommands.VerifyKioskCredential{
			CredentialId: cid, Secret: secret, VerifiedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected revoked credential rejection, got %v", err)
		}
	})

	t.Run("kiosk-credential-revocation-idempotent", func(t *testing.T) {
		slug := "kiosk-credential-revocation-idempotent"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		pid := uuid.New().String()
		cid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Revoke User", Email: uniqueEmail("rv"), Phone: "+1-555-0107", DateOfBirth: "1995-05-05", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.IssueKioskCredential{
			CredentialId: cid, PatientId: pid, Secret: "sec-rev", ExpiresAt: timestamppb.New(time.Now().UTC().Add(time.Hour)), IssuedAt: tsNow(),
		}); err != nil {
			t.Fatalf("issue: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RevokeKioskCredential{
			CredentialId: cid, Reason: "manual", RevokedAt: tsNow(),
		}); err != nil {
			t.Fatalf("revoke 1: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RevokeKioskCredential{
			CredentialId: cid, Reason: "manual", RevokedAt: tsNow(),
		}); err != nil {
			t.Fatalf("revoke 2 (idempotent): %v", err)
		}
	})

	t.Run("patient-erasure-revokes-kiosk-credentials", func(t *testing.T) {
		slug := "patient-erasure-revokes-kiosk-credentials"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		poCtx := actorCtx(slug, auth.RolePrivacyOfficer, "po-1")
		pid := uuid.New().String()
		cid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Erase User", Email: uniqueEmail("er1"), Phone: "+1-555-0108", DateOfBirth: "1996-06-06", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.IssueKioskCredential{
			CredentialId: cid, PatientId: pid, Secret: "sec-erase", ExpiresAt: timestamppb.New(time.Now().UTC().Add(time.Hour)), IssuedAt: tsNow(),
		}); err != nil {
			t.Fatalf("issue: %v", err)
		}
		if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
			PatientId: pid, Reason: "gdpr", ErasedAt: tsNow(),
		}); err != nil {
			t.Fatalf("erase 1: %v", err)
		}
		waitForKioskCredStatus(t, pid, cid, "revoked")
		waitForPatientErasedInConsultations(t, pid)
		if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
			PatientId: pid, Reason: "gdpr", ErasedAt: tsNow(),
		}); err != nil {
			t.Fatalf("erase 2 (idempotent): %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
			QueueId: "q-" + uuid.New().String()[:8], EntryId: uuid.New().String(), PatientId: pid, Priority: "normal", CheckedInAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected post-erasure check-in rejection, got %v", err)
		}
	})

	t.Run("queue-emergency-triage-and-escalation", func(t *testing.T) {
		slug := "queue-emergency-triage-and-escalation"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		cliCtx := actorCtx(slug, auth.RoleClinician, "cli-1")
		pid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		eid := uuid.New().String()

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Escalation User", Email: uniqueEmail("esc"), Phone: "+1-555-0109", DateOfBirth: "1990-09-09", RegisteredAt: tsNow(),
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		waitForPatientProfile(t, pid)
		if err := env.cmdBus.Dispatch(recCtx, &reccommandsv2.CheckInPatient{
			QueueId: qid, EntryId: eid, PatientId: pid, Priority: "normal", CheckedInAt: tsNow(), InitiatedByKiosk: false,
		}); err != nil {
			t.Fatalf("check-in: %v", err)
		}
		if err := env.cmdBus.Dispatch(recCtx, &reccommandsv2.EscalateQueueEntryPriority{
			QueueId: qid, EntryId: eid, NewPriority: "urgent", Reason: "worsening pain", EscalatedAt: tsNow(),
		}); err != nil {
			t.Fatalf("escalate normal->urgent: %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &reccommandsv2.EscalateQueueEntryPriority{
			QueueId: qid, EntryId: eid, NewPriority: "emergency", Reason: "chest pressure", EscalatedAt: tsNow(),
		}); err != nil {
			t.Fatalf("escalate urgent->emergency: %v", err)
		}
		// Downward escalation rejected.
		if err := env.cmdBus.Dispatch(recCtx, &reccommandsv2.EscalateQueueEntryPriority{
			QueueId: qid, EntryId: eid, NewPriority: "normal", Reason: "oops", EscalatedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected downward escalation rejected, got %v", err)
		}
		if err := env.cmdBus.Dispatch(cliCtx, &reccommands.CallNextPatient{
			QueueId: qid, RoomCode: "ER-1", CalledAt: tsNow(),
		}); err != nil {
			t.Fatalf("call-next: %v", err)
		}
		waitForConsultationStatus(t, eid, "pending")
		// Escalating after call rejected.
		if err := env.cmdBus.Dispatch(cliCtx, &reccommandsv2.EscalateQueueEntryPriority{
			QueueId: qid, EntryId: eid, NewPriority: "emergency", Reason: "too late", EscalatedAt: tsNow(),
		}); !command.IsRejected(err) {
			t.Fatalf("expected escalation after call rejected, got %v", err)
		}
	})

	t.Run("kiosk-high-priority-checkin-rejected", func(t *testing.T) {
		slug := "kiosk-high-priority-checkin-rejected"
		recCtx := actorCtx(slug, auth.RoleReceptionist, "rec-1")
		kioskCtx := actorCtx(slug, auth.RoleKiosk, "kiosk-1")
		pid := uuid.New().String()
		cid := uuid.New().String()
		qid := "q-" + uuid.New().String()[:8]
		secret := "kiosk-hp-secret"

		if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
			PatientId: pid, FullName: "Kiosk HP User", Email: uniqueEmail("khp"), Phone: "+1-555-0110", DateOfBirth: "1991-11-11", RegisteredAt: tsNow(),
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
			QueueId: qid, EntryId: uuid.New().String(), PatientId: pid, Priority: "emergency", CheckedInAt: tsNow(), InitiatedByKiosk: true,
		}); !command.IsRejected(err) {
			t.Fatalf("expected kiosk emergency check-in rejected, got %v", err)
		}
	})
}
