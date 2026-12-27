//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	condomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	consub "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	consultationscommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consultationsqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	recsub "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/subscribers"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptioneventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func strPtr(s string) *string { return &s }

func TestScenarioRegisterPatientAndDuplicateRejection(t *testing.T) {
	h := newTestHarness(t, true)
	ctx := actorCtx("register-patient-and-duplicate-rejection", auth.RoleReceptionist, "rec-1")
	now := time.Now().UTC()

	p1 := newUUID()
	if err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.RegisterPatient{
		PatientId: p1, FullName: "Ada Lovelace", DateOfBirth: "1990-01-15",
		ContactPhone: "+1 555-0100", ContactEmail: strPtr("ada@example.com"), RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("RegisterPatient: %v", err)
	}

	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.RegisterPatient{
		PatientId: newUUID(), FullName: "Ada Duplicate", DateOfBirth: "1990-01-15",
		ContactPhone: "+1 555-0100", ContactEmail: strPtr("other@example.com"), RegisteredAt: timestamppb.New(now),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrConflict) {
		t.Fatalf("expected conflict rejection, got %v", err)
	}
}

func TestScenarioIssueAndVerifyKioskCredential(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("issue-and-verify-kiosk-credential", auth.RoleReceptionist, "rec-1")
	kioskCtx := actorCtx("issue-and-verify-kiosk-credential", auth.RoleKiosk, "kiosk-1")
	now := time.Now().UTC()
	credID := newUUID()

	if err := h.cmdBus.Dispatch(recCtx, &receptioncommandsv1.IssueKioskCredential{
		CredentialId: credID, KioskId: "lobby-1", Label: "Lobby", Secret: "top-secret-value-1234567890",
		ExpiresAt: timestamppb.New(now.Add(24 * time.Hour)), IssuedAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("IssueKioskCredential: %v", err)
	}
	if err := h.cmdBus.Dispatch(kioskCtx, &receptioncommandsv1.VerifyKioskCredential{
		CredentialId: credID, Secret: "top-secret-value-1234567890", VerifiedAt: timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("VerifyKioskCredential: %v", err)
	}
}

func TestScenarioVerifyInvalidKioskCredentialRejected(t *testing.T) {
	h := newTestHarness(t, true)
	ctx := actorCtx("verify-invalid-kiosk-credential-rejected", auth.RoleKiosk, "kiosk-1")
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.VerifyKioskCredential{
		CredentialId: newUUID(), Secret: "wrong", VerifiedAt: timestamppb.New(time.Now().UTC()),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrUnauthorized) {
		t.Fatalf("expected unauthorized rejection, got %v", err)
	}
}

func TestScenarioQueueCancelWaitingEntry(t *testing.T) {
	h := newTestHarness(t, true)
	ctx := actorCtx("queue-cancel-waiting-entry", auth.RoleReceptionist, "rec-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, ctx, pID, "+15550201", now)
	mustCheckIn(t, h, ctx, qID, pID, "2026-12-27", "normal", now)
	if err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CancelQueueEntry{
		QueueEntryId: qID, Reason: "patient_request", CancelledAt: timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("CancelQueueEntry: %v", err)
	}
}

func TestScenarioQueueNoShowAfterCall(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("queue-no-show-after-call", auth.RoleReceptionist, "rec-1")
	kioskCtx := actorCtx("queue-no-show-after-call", auth.RoleKiosk, "kiosk-1")
	clinCtx := actorCtx("queue-no-show-after-call", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550202", now)
	mustCheckIn(t, h, kioskCtx, qID, pID, "2026-12-27", "normal", now)
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	if err := h.cmdBus.Dispatch(recCtx, &receptioncommandsv1.MarkQueueEntryNoShow{
		QueueEntryId: qID, MarkedAt: timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("MarkQueueEntryNoShow: %v", err)
	}
}

func TestScenarioQueueDuplicateActiveCheckInRejected(t *testing.T) {
	h := newTestHarness(t, true)
	ctx := actorCtx("queue-duplicate-active-checkin-rejected", auth.RoleReceptionist, "rec-1")
	now := time.Now().UTC()
	pID := newUUID()

	mustRegister(t, h, ctx, pID, "+15550203", now)
	mustCheckIn(t, h, ctx, newUUID(), pID, "2026-12-27", "normal", now)
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CheckInPatient{
		QueueEntryId: newUUID(), PatientId: pID, ClinicDay: "2026-12-27", Priority: "urgent", CheckedInAt: timestamppb.New(now),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrConflict) {
		t.Fatalf("expected conflict rejection, got %v", err)
	}
}

func TestScenarioQueueKioskNonNormalPriorityRejected(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("queue-kiosk-non-normal-priority-rejected", auth.RoleReceptionist, "rec-1")
	kioskCtx := actorCtx("queue-kiosk-non-normal-priority-rejected", auth.RoleKiosk, "kiosk-1")
	now := time.Now().UTC()
	pID := newUUID()

	mustRegister(t, h, recCtx, pID, "+15550210", now)
	err := h.cmdBus.Dispatch(kioskCtx, &receptioncommandsv1.CheckInPatient{
		QueueEntryId: newUUID(), PatientId: pID, ClinicDay: "2026-12-27", Priority: "urgent", CheckedInAt: timestamppb.New(now),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrForbidden) {
		t.Fatalf("expected forbidden rejection for kiosk urgent check-in, got %v", err)
	}
}

func TestScenarioQueueEscalateWaitingPriority(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("queue-escalate-waiting-priority", auth.RoleReceptionist, "rec-1")
	kioskCtx := actorCtx("queue-escalate-waiting-priority", auth.RoleKiosk, "kiosk-1")
	clinCtx := actorCtx("queue-escalate-waiting-priority", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550211", now)
	mustCheckIn(t, h, kioskCtx, qID, pID, "2026-12-27", "normal", now)
	if err := h.cmdBus.Dispatch(recCtx, &receptioncommandsv1.EscalateQueueEntryPriority{
		QueueEntryId: qID, NewPriority: "urgent", Reason: "Rising temperature",
		EscalatedBy: "rec-1", EscalatedAt: timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("EscalateQueueEntryPriority by Receptionist: %v", err)
	}
	if err := h.cmdBus.Dispatch(clinCtx, &receptioncommandsv1.EscalateQueueEntryPriority{
		QueueEntryId: qID, NewPriority: "emergency", Reason: "Acute distress",
		EscalatedBy: "dr-1", EscalatedAt: timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("EscalateQueueEntryPriority by Clinician: %v", err)
	}
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")

	cID := mustFindConsultationID(t, h, clinCtx, qID)
	con, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](clinCtx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{ConsultationId: cID})
	if err != nil {
		t.Fatalf("GetConsultationSummary: %v", err)
	}
	if con.TriagePriority == nil || *con.TriagePriority != "emergency" {
		t.Fatalf("expected triage_priority emergency on consultation, got %v", con.TriagePriority)
	}
}

func TestScenarioQueueEscalateDowngradeRejected(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("queue-escalate-downgrade-rejected", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("queue-escalate-downgrade-rejected", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550212", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "urgent", now)
	err := h.cmdBus.Dispatch(clinCtx, &receptioncommandsv1.EscalateQueueEntryPriority{
		QueueEntryId: qID, NewPriority: "normal", Reason: "Attempted downgrade",
		EscalatedBy: "dr-1", EscalatedAt: timestamppb.New(now.Add(time.Minute)),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrInvalidInput) {
		t.Fatalf("expected invalid input rejection on downgrade, got %v", err)
	}
}

func TestScenarioQueueNoShowBeforeCallRejected(t *testing.T) {
	h := newTestHarness(t, true)
	ctx := actorCtx("queue-no-show-before-call-rejected", auth.RoleReceptionist, "rec-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, ctx, pID, "+15550204", now)
	mustCheckIn(t, h, ctx, qID, pID, "2026-12-27", "normal", now)
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.MarkQueueEntryNoShow{
		QueueEntryId: qID, MarkedAt: timestamppb.New(now.Add(time.Minute)),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrConflict) {
		t.Fatalf("expected conflict rejection, got %v", err)
	}
}

func TestScenarioQueueCallEmptyRejected(t *testing.T) {
	h := newTestHarness(t, true)
	ctx := actorCtx("queue-call-empty-rejected", auth.RoleClinician, "dr-1")
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CallNextPatient{
		ClinicDay: "2026-12-27", CalledBy: "dr-1", CalledAt: timestamppb.New(time.Now().UTC()),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrNotFound) {
		t.Fatalf("expected not-found rejection, got %v", err)
	}
}

func TestScenarioConsultationHappyCompletion(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("consultation-happy-completion", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("consultation-happy-completion", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550301", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "normal", now)
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	cID := mustFindConsultationID(t, h, clinCtx, qID)

	mustStart(t, h, clinCtx, cID, now)
	mustNote(t, h, clinCtx, cID, "Mild headache", now)
	mustOutcome(t, h, clinCtx, cID, "resolved", strPtr("Rest advised"), now)
	mustComplete(t, h, clinCtx, cID, nil, nil, now)
}

func TestScenarioConsultationCompleteWithReferral(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("consultation-complete-with-referral", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("consultation-complete-with-referral", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550310", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "normal", now)
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	cID := mustFindConsultationID(t, h, clinCtx, qID)

	mustStart(t, h, clinCtx, cID, now)
	mustOutcome(t, h, clinCtx, cID, "referred", strPtr("Needs specialist"), now)
	mustComplete(t, h, clinCtx, cID, strPtr("cardiology"), strPtr("Echo follow-up notes"), now)
	h.relayConsultationsOutbox(t, clinCtx)

	board, err := query.Execute[*receptionqueriesv1.QueueBoard](recCtx, h.queryBus, &receptionqueriesv1.ListQueueBoard{ClinicDay: "2026-12-27", Limit: 10})
	if err != nil || len(board.GetItems()) != 1 {
		t.Fatalf("expected 1 board entry, got %+v (err=%v)", board, err)
	}
	entry := board.GetItems()[0]
	if !entry.GetSpecialistReferralRequested() || entry.GetReferralSpecialty() != "cardiology" {
		t.Fatalf("expected specialist referral recorded on queue_board, got %+v", entry)
	}
}

func TestScenarioConsultationReferralMissingSpecialtyRejected(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("consultation-referral-missing-specialty-rejected", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("consultation-referral-missing-specialty-rejected", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550311", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "normal", now)
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	cID := mustFindConsultationID(t, h, clinCtx, qID)
	mustStart(t, h, clinCtx, cID, now)
	mustOutcome(t, h, clinCtx, cID, "referred", nil, now)

	err := h.cmdBus.Dispatch(clinCtx, &consultationscommandsv1.CompleteConsultation{
		ConsultationId: cID, ClinicianId: "dr-1", CompletedAt: timestamppb.New(now.Add(3 * time.Minute)),
	})
	if !command.IsRejected(err) {
		t.Fatalf("expected rejection for referred without specialty, got %v", err)
	}
}

func TestScenarioConsultationCompleteWithoutOutcomeRejected(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("consultation-complete-without-outcome-rejected", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("consultation-complete-without-outcome-rejected", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550302", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "normal", now)
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	cID := mustFindConsultationID(t, h, clinCtx, qID)
	mustStart(t, h, clinCtx, cID, now)

	err := h.cmdBus.Dispatch(clinCtx, &consultationscommandsv1.CompleteConsultation{
		ConsultationId: cID, ClinicianId: "dr-1", CompletedAt: timestamppb.New(now.Add(2 * time.Minute)),
	})
	if !command.IsRejected(err) {
		t.Fatalf("expected rejection without outcome, got %v", err)
	}
}

func TestScenarioConsultationNoteAfterCompleteRejected(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("consultation-note-after-complete-rejected", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("consultation-note-after-complete-rejected", auth.RoleClinician, "dr-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550303", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "normal", now)
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	cID := mustFindConsultationID(t, h, clinCtx, qID)
	mustStart(t, h, clinCtx, cID, now)
	mustOutcome(t, h, clinCtx, cID, "resolved", nil, now)
	mustComplete(t, h, clinCtx, cID, nil, nil, now)

	err := h.cmdBus.Dispatch(clinCtx, &consultationscommandsv1.RecordConsultationNote{
		ConsultationId: cID, NoteId: newUUID(), ClinicianId: "dr-1", NoteText: "late note", RecordedAt: timestamppb.New(now.Add(4 * time.Minute)),
	})
	if !command.IsRejected(err) {
		t.Fatalf("expected rejection after complete, got %v", err)
	}
}

func TestScenarioClinicVisitAndGDPRErasure(t *testing.T) {
	h := newTestHarness(t, true)
	recCtx := actorCtx("clinic-visit-and-gdpr-erasure", auth.RoleReceptionist, "rec-1")
	clinCtx := actorCtx("clinic-visit-and-gdpr-erasure", auth.RoleClinician, "dr-1")
	poCtx := actorCtx("clinic-visit-and-gdpr-erasure", auth.RolePrivacyOfficer, "po-1")
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()

	mustRegister(t, h, recCtx, pID, "+15550401", now)
	mustCheckIn(t, h, recCtx, qID, pID, "2026-12-27", "normal", now)
	if err := h.cmdBus.Dispatch(clinCtx, &receptioncommandsv1.EscalateQueueEntryPriority{
		QueueEntryId: qID, NewPriority: "urgent", Reason: "Rapidly worsening pain",
		EscalatedBy: "dr-1", EscalatedAt: timestamppb.New(now.Add(30 * time.Second)),
	}); err != nil {
		t.Fatalf("EscalateQueueEntryPriority: %v", err)
	}
	h.dispatchCallNextAndRelay(t, clinCtx, "2026-12-27")
	cID := mustFindConsultationID(t, h, clinCtx, qID)
	mustStart(t, h, clinCtx, cID, now)
	mustNote(t, h, clinCtx, cID, "Sensitive visit note", now)
	mustOutcome(t, h, clinCtx, cID, "referred", strPtr("Sensitive summary"), now)
	mustComplete(t, h, clinCtx, cID, strPtr("neurology"), strPtr("Sensitive referral notes"), now)
	h.relayConsultationsOutbox(t, clinCtx)

	h.dispatchEraseAndRelay(t, poCtx, pID)
	// Idempotent re-erasure (zero-event noop)
	h.dispatchEraseAndRelay(t, poCtx, pID)

	// Post-erasure check-in rejected
	err := h.cmdBus.Dispatch(recCtx, &receptioncommandsv1.CheckInPatient{
		QueueEntryId: newUUID(), PatientId: pID, ClinicDay: "2026-12-27", Priority: "normal", CheckedInAt: timestamppb.New(now.Add(10 * time.Minute)),
	})
	if !command.IsRejected(err) || !errors.Is(err, recpublic.ErrNotFound) {
		t.Fatalf("expected post-erasure check-in rejection, got %v", err)
	}
}

// Untraced probes verify canary secrecy, key non-resurrection, triage ordering, dual-publish ordering,
// Release 1 backward compatibility, and DLQ durability in both schemas.
func TestUntracedEncryptionCanaryAndKeyNonResurrection(t *testing.T) {
	h := newTestHarness(t, false)
	ctx := context.Background()
	now := time.Now().UTC()
	pID, qID := newUUID(), newUUID()
	canary := "CANARY-INT-9f8e7d6c"

	if err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.RegisterPatient{
		PatientId: pID, FullName: canary + "-name", DateOfBirth: "1985-05-05",
		ContactPhone: "+15559991111", ContactEmail: strPtr(canary + "@example.invalid"), RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("RegisterPatient: %v", err)
	}
	mustCheckIn(t, h, ctx, qID, pID, "2026-12-27", "urgent", now)
	h.dispatchCallNextAndRelay(t, ctx, "2026-12-27")
	cID := mustFindConsultationID(t, h, ctx, qID)
	mustStart(t, h, ctx, cID, now)
	mustNote(t, h, ctx, cID, canary+"-note", now)
	mustOutcome(t, h, ctx, cID, "follow_up_required", strPtr(canary+"-summary-1"), now)
	mustOutcome(t, h, ctx, cID, "referred", strPtr(canary+"-summary-2"), now.Add(time.Second))
	mustComplete(t, h, ctx, cID, strPtr("cardiology"), strPtr(canary+"-refnotes"), now)
	h.relayConsultationsOutbox(t, ctx)

	// Assert both historical outcomes were retained before erasure.
	var outcomeHistCount int
	if err := h.pools.ConsultationsWorker.QueryRow(ctx, `SELECT count(*) FROM consultations.consultation_outcomes WHERE consultation_id = $1`, cID).Scan(&outcomeHistCount); err != nil {
		t.Fatalf("count outcome history: %v", err)
	}
	if outcomeHistCount != 2 {
		t.Fatalf("expected 2 retained outcome history rows, got %d", outcomeHistCount)
	}

	// Assert zero plaintext canaries in PostgreSQL BYTEA/TEXT columns across BOTH schemas
	// (using role-scoped ReceptionRO / ConsultationsRO pools via schemaiso.InReadTx and failing loudly on any error).
	type canaryCheck struct {
		name string
		pool schemaiso.TxBeginner
		sql  string
	}
	for _, chk := range []canaryCheck{
		{"reception.patients", h.pools.ReceptionRO, `SELECT count(*) FROM reception.patients WHERE encode(full_name,'escape') LIKE $1 OR encode(date_of_birth,'escape') LIKE $1 OR encode(contact_phone,'escape') LIKE $1 OR encode(contact_email,'escape') LIKE $1`},
		{"reception.outbox", h.pools.ReceptionRO, `SELECT count(*) FROM reception.outbox WHERE encode(payload,'escape') LIKE $1 OR metadata::text LIKE $1`},
		{"reception.queue_entries", h.pools.ReceptionRO, `SELECT count(*) FROM reception.queue_entries WHERE COALESCE(referral_specialty,'') LIKE $1 OR COALESCE(last_escalation_reason,'') LIKE $1`},
		{"reception.queue_priority_escalations", h.pools.ReceptionRO, `SELECT count(*) FROM reception.queue_priority_escalations WHERE reason LIKE $1`},
		{"consultations.consultations", h.pools.ConsultationsRO, `SELECT count(*) FROM consultations.consultations WHERE encode(outcome_summary,'escape') LIKE $1 OR encode(referral_notes,'escape') LIKE $1`},
		{"consultations.consultation_outcomes", h.pools.ConsultationsRO, `SELECT count(*) FROM consultations.consultation_outcomes WHERE encode(outcome_summary,'escape') LIKE $1`},
		{"consultations.consultation_notes", h.pools.ConsultationsRO, `SELECT count(*) FROM consultations.consultation_notes WHERE encode(note_text,'escape') LIKE $1`},
		{"consultations.outbox", h.pools.ConsultationsRO, `SELECT count(*) FROM consultations.outbox WHERE encode(payload,'escape') LIKE $1 OR metadata::text LIKE $1`},
	} {
		var cnt int
		err := schemaiso.InReadTx(ctx, chk.pool, func(txCtx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(txCtx, chk.sql, "%"+canary+"%").Scan(&cnt)
		})
		if err != nil {
			t.Fatalf("canary secrecy query %s failed: %v", chk.name, err)
		}
		if cnt > 0 {
			t.Fatalf("plaintext canary leaked in %s (count=%d)", chk.name, cnt)
		}
	}

	// Erase patient and verify redacted summary + scrubbed referral_notes + preserved non-PII history.
	h.dispatchEraseAndRelay(t, ctx, pID)
	var unredactedOutcomes int
	if err := h.pools.ConsultationsWorker.QueryRow(ctx, `SELECT count(*) FROM consultations.consultation_outcomes WHERE consultation_id = $1 AND (outcome_summary IS NOT NULL OR redacted = FALSE)`, cID).Scan(&unredactedOutcomes); err != nil {
		t.Fatalf("check redacted outcomes: %v", err)
	}
	if unredactedOutcomes != 0 {
		t.Fatalf("expected all outcome history rows scrubbed and redacted, got %d unredacted", unredactedOutcomes)
	}
	var rawRefNotes []byte
	if err := h.pools.ConsultationsWorker.QueryRow(ctx, `SELECT referral_notes FROM consultations.consultations WHERE consultation_id = $1`, cID).Scan(&rawRefNotes); err != nil {
		t.Fatalf("check scrubbed referral_notes: %v", err)
	}
	if rawRefNotes != nil {
		t.Fatalf("expected referral_notes scrubbed to NULL in DB, got %d bytes", len(rawRefNotes))
	}

	con, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](ctx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{ConsultationId: cID})
	if err != nil || !con.GetPersonalDataErased() || con.OutcomeSummary != nil || con.ReferralNotes != nil ||
		con.GetOutcomeCode() != "referred" || con.GetReferralSpecialty() != "cardiology" || con.GetTriagePriority() != "urgent" {
		t.Fatalf("expected preserved non-PII metadata with scrubbed PII, got %+v (err=%v)", con, err)
	}

	// Reception referral notation survives GDPR erasure intact.
	board, err := query.Execute[*receptionqueriesv1.QueueBoard](ctx, h.queryBus, &receptionqueriesv1.ListQueueBoard{ClinicDay: "2026-12-27", Limit: 10})
	if err != nil || len(board.GetItems()) != 1 || !board.GetItems()[0].GetSpecialistReferralRequested() || board.GetItems()[0].GetReferralSpecialty() != "cardiology" {
		t.Fatalf("expected reception referral notation preserved after erasure, got %+v (err=%v)", board, err)
	}

	// Out-of-order delayed PrepareConsultation for an erased patient must NOT resurrect a DEK.
	q2 := newUUID()
	c2 := newUUID()
	if err := h.cmdBus.Dispatch(ctx, condomain.PrepareConsultation{
		ConsultationID: c2, QueueEntryID: q2, PatientID: pID, CalledBy: "dr-1", CalledAt: now, TriagePriority: strPtr("normal"),
	}); err != nil {
		t.Fatalf("late PrepareConsultation: %v", err)
	}
	var keyCount int
	if err := h.pools.ConsultationsWorker.QueryRow(ctx, `SELECT count(*) FROM consultations.encryption_keys WHERE scope_id = $1`, pID).Scan(&keyCount); err != nil {
		t.Fatalf("count keys: %v", err)
	}
	if keyCount != 0 {
		t.Fatalf("expected 0 active encryption keys for erased patient, got %d", keyCount)
	}
}

func TestUntracedTriageOrderingAndConcurrentSkipLocked(t *testing.T) {
	h := newTestHarness(t, false)
	ctx := context.Background()
	now := time.Now().UTC()

	pStd, pNorm, pUrg, pEmg := newUUID(), newUUID(), newUUID(), newUUID()
	mustRegister(t, h, ctx, pStd, "+15558880001", now)
	mustRegister(t, h, ctx, pNorm, "+15558880002", now)
	mustRegister(t, h, ctx, pUrg, "+15558880003", now)
	mustRegister(t, h, ctx, pEmg, "+15558880004", now)

	// Check in standard first, normal second, urgent third, emergency fourth.
	mustCheckIn(t, h, ctx, newUUID(), pStd, "2026-12-27", "standard", now)
	mustCheckIn(t, h, ctx, newUUID(), pNorm, "2026-12-27", "normal", now.Add(time.Second))
	mustCheckIn(t, h, ctx, newUUID(), pUrg, "2026-12-27", "urgent", now.Add(2*time.Second))
	mustCheckIn(t, h, ctx, newUUID(), pEmg, "2026-12-27", "emergency", now.Add(3*time.Second))

	board, err := query.Execute[*receptionqueriesv1.QueueBoard](ctx, h.queryBus, &receptionqueriesv1.ListQueueBoard{ClinicDay: "2026-12-27", Limit: 10})
	if err != nil || board.GetTotal() != 4 {
		t.Fatalf("expected 4 entries, got %+v (err=%v)", board, err)
	}
	wantOrder := []string{pEmg, pUrg, pStd, pNorm}
	for i, want := range wantOrder {
		if board.GetItems()[i].GetPatientId() != want {
			t.Fatalf("queue_board[%d] = %s, want %s (priority=%s)", i, board.GetItems()[i].GetPatientId(), want, board.GetItems()[i].GetPriority())
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CallNextPatient{
				ClinicDay: "2026-12-27", CalledBy: "dr-concurrent", CalledAt: timestamppb.New(now.Add(time.Duration(idx+10) * time.Second)),
			})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent call %d failed: %v", i, err)
		}
	}
	boardAfter, err := query.Execute[*receptionqueriesv1.QueueBoard](ctx, h.queryBus, &receptionqueriesv1.ListQueueBoard{ClinicDay: "2026-12-27", Status: strPtr("called"), Limit: 10})
	if err != nil || boardAfter.GetTotal() != 4 {
		t.Fatalf("expected all 4 entries called without double-calling, got %+v (err=%v)", boardAfter, err)
	}
}

func TestUntracedDualPublishOrderingV1ThenV2AndV2ThenV1(t *testing.T) {
	h := newTestHarness(t, false)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	makeV1Msg := func(qID, pID string) *message.Message {
		evID := newUUID()
		payload, err := proto.Marshal(&receptioneventsv1.PatientCalledIntegrationEvent{
			EventId: evID, QueueEntryId: qID, PatientId: pID, CalledBy: "dr-1", CalledAt: timestamppb.New(now),
		})
		if err != nil {
			t.Fatal(err)
		}
		m := message.NewMessage(evID, payload)
		m.SetContext(ctx)
		_ = (messaging.Envelope{
			Kind: messaging.KindEvent, Scope: messaging.ScopeContract, Type: "PatientCalled",
			BC: "reception", ContentType: messaging.ContentTypeProtobuf, EventID: evID, TraceID: evID,
			Encryption: messaging.EncryptionNone,
		}).ApplyToMap(m.Metadata)
		return m
	}
	makeV2Msg := func(qID, pID, prio string) *message.Message {
		evID := newUUID()
		payload, err := proto.Marshal(&receptioneventsv1.PatientCalledV2IntegrationEvent{
			EventId: evID, QueueEntryId: qID, PatientId: pID, CalledBy: "dr-1", CalledAt: timestamppb.New(now), Priority: prio,
		})
		if err != nil {
			t.Fatal(err)
		}
		m := message.NewMessage(evID, payload)
		m.SetContext(ctx)
		_ = (messaging.Envelope{
			Kind: messaging.KindEvent, Scope: messaging.ScopeContract, Type: "PatientCalled",
			BC: "reception", ContentType: messaging.ContentTypeProtobuf, EventID: evID, TraceID: evID,
			Encryption: messaging.EncryptionNone,
		}).ApplyToMap(m.Metadata)
		return m
	}

	// Case 1: v1 arrives first (NULL), then v2 arrives second ("emergency") -> fills NULL once.
	q1, p1 := newUUID(), newUUID()
	if err := h.calledV1Sub.Handle(makeV1Msg(q1, p1)); err != nil {
		t.Fatalf("v1 first: %v", err)
	}
	if err := h.calledV2Sub.Handle(makeV2Msg(q1, p1, "emergency")); err != nil {
		t.Fatalf("v2 second: %v", err)
	}
	// Repeat v2 with different priority -> must NOT overwrite existing value.
	if err := h.calledV2Sub.Handle(makeV2Msg(q1, p1, "normal")); err != nil {
		t.Fatalf("v2 repeat: %v", err)
	}
	c1ID := mustFindConsultationID(t, h, ctx, q1)
	c1, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](ctx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{ConsultationId: c1ID})
	if err != nil || c1.GetTriagePriority() != "emergency" {
		t.Fatalf("expected triage_priority emergency (never overwritten), got %+v (err=%v)", c1, err)
	}

	// Case 2: v2 arrives first ("urgent"), then v1 arrives second (nil) -> stays "urgent".
	q2, p2 := newUUID(), newUUID()
	if err := h.calledV2Sub.Handle(makeV2Msg(q2, p2, "urgent")); err != nil {
		t.Fatalf("v2 first: %v", err)
	}
	if err := h.calledV1Sub.Handle(makeV1Msg(q2, p2)); err != nil {
		t.Fatalf("v1 second: %v", err)
	}
	c2ID := mustFindConsultationID(t, h, ctx, q2)
	c2, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](ctx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{ConsultationId: c2ID})
	if err != nil || c2.GetTriagePriority() != "urgent" {
		t.Fatalf("expected triage_priority urgent, got %+v (err=%v)", c2, err)
	}
}

func TestUntracedRelease1BackwardCompatibility(t *testing.T) {
	h := newTestHarness(t, false)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	pLegacy, pNormal := newUUID(), newUUID()
	mustRegister(t, h, ctx, pLegacy, "+15557770001", now)
	mustRegister(t, h, ctx, pNormal, "+15557770002", now)

	// Insert a legacy Release 1 'standard' queue row directly (no referral or escalation columns).
	qLegacy := newUUID()
	adminPool, err := pgxpool.New(ctx, testAdminDSN)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	defer adminPool.Close()

	if _, err := adminPool.Exec(ctx, `
		INSERT INTO reception.queue_entries (
			queue_entry_id, patient_id, clinic_day, queue_number, priority, status, checked_in_at, version
		) VALUES ($1, $2, '2026-12-27'::date, 1, 'standard', 'waiting', $3, 1)
	`, qLegacy, pLegacy, now); err != nil {
		t.Fatalf("insert legacy queue row: %v", err)
	}
	// Check in a Release 2 'normal' patient later; legacy 'standard' must rank identically and go first (FIFO).
	if _, err := adminPool.Exec(ctx, `
		INSERT INTO reception.queue_day_counters (clinic_day, last_number) VALUES ('2026-12-27'::date, 1)
		ON CONFLICT (clinic_day) DO UPDATE SET last_number = GREATEST(reception.queue_day_counters.last_number, 1)
	`); err != nil {
		t.Fatalf("seed counter: %v", err)
	}
	qNormal := newUUID()
	mustCheckIn(t, h, ctx, qNormal, pNormal, "2026-12-27", "normal", now.Add(time.Minute))

	board, err := query.Execute[*receptionqueriesv1.QueueBoard](ctx, h.queryBus, &receptionqueriesv1.ListQueueBoard{ClinicDay: "2026-12-27", Limit: 10})
	if err != nil || board.GetTotal() != 2 {
		t.Fatalf("expected 2 entries on queue_board, got %+v (err=%v)", board, err)
	}
	if board.GetItems()[0].GetQueueEntryId() != qLegacy || board.GetItems()[0].GetPriority() != "standard" || board.GetItems()[0].GetSpecialistReferralRequested() {
		t.Fatalf("expected legacy standard row first with specialist_referral_requested=false, got %+v", board.GetItems()[0])
	}

	// CallNext selects legacy 'standard' ahead of newer 'normal'.
	if err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CallNextPatient{
		ClinicDay: "2026-12-27", CalledBy: "dr-legacy", CalledAt: timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("CallNextPatient legacy: %v", err)
	}
	called, err := query.Execute[*receptionqueriesv1.QueueEntryView](ctx, h.queryBus, &receptionqueriesv1.GetCalledQueueEntry{
		ClinicDay: "2026-12-27", CalledBy: "dr-legacy", CalledAt: timestamppb.New(now.Add(2 * time.Minute)),
	})
	if err != nil || called.GetQueueEntryId() != qLegacy {
		t.Fatalf("expected legacy standard entry called first, got %+v (err=%v)", called, err)
	}

	// Insert a legacy Release 1 consultation row directly with NULL triage_priority, referral_specialty, referral_notes.
	cLegacy := newUUID()
	if _, err := adminPool.Exec(ctx, `
		INSERT INTO consultations.consultations (
			consultation_id, queue_entry_id, patient_id, triage_priority, status, called_by, clinician_id, outcome_code, referral_specialty, referral_notes, called_at, started_at, completed_at, version
		) VALUES ($1, $2, $3, NULL, 'completed', 'dr-legacy', 'dr-legacy', 'resolved', NULL, NULL, $4, $4, $4, 3)
	`, cLegacy, qLegacy, pLegacy, now); err != nil {
		t.Fatalf("insert legacy consultation: %v", err)
	}

	// Verify load & display with NULL optional Release 2 fields.
	con, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](ctx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{ConsultationId: cLegacy})
	if err != nil {
		t.Fatalf("GetConsultationSummary legacy: %v", err)
	}
	if con.TriagePriority != nil || con.ReferralSpecialty != nil || con.ReferralNotes != nil {
		t.Fatalf("expected nil Release 2 optional fields on legacy row, got %+v", con)
	}

	// Verify GDPR erasure works seamlessly on legacy rows.
	h.dispatchEraseAndRelay(t, ctx, pLegacy)
	conAfter, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](ctx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{ConsultationId: cLegacy})
	if err != nil || !conAfter.GetPersonalDataErased() || conAfter.GetOutcomeCode() != "resolved" {
		t.Fatalf("expected legacy consultation cleanly erased with outcome preserved, got %+v (err=%v)", conAfter, err)
	}
}

func TestUntracedDLQDurabilityBothSchemas(t *testing.T) {
	h := newTestHarness(t, false)
	ctx := context.Background()

	// 1. Consultations DLQ (patient_erased.v1)
	conDLQ, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable("consultations.dlq_entries"),
		dlqpostgres.WithArchiveTable("consultations.dlq_archive"),
	)
	if err != nil {
		t.Fatalf("con dlqpostgres.New: %v", err)
	}
	conMW := consub.NewDLQMiddleware(h.pools.ConsultationsWorker, conDLQ, "consultations.patient_erased.v1", recpublic.TopicPatientErasedV1, 3)
	conHandler := conMW(func(msg *message.Message) ([]*message.Message, error) {
		return nil, h.erasedSub.Handle(msg)
	})
	p1 := newUUID()
	badCon := message.NewMessage(newUUID(), []byte(`{"malformed":true}`))
	badCon.Metadata.Set("patient_id", p1)
	badCon.SetContext(ctx)
	if _, err := conHandler(badCon); err != nil {
		t.Fatalf("consultations dlq middleware returned error: %v", err)
	}
	conEntries, err := conDLQ.List(ctx, h.pools.ConsultationsWorker, dlq.ListFilter{Limit: 10})
	if err != nil || len(conEntries) != 1 || !strings.Contains(string(conEntries[0].Payload), "malformed") || conEntries[0].SubjectID != p1 {
		t.Fatalf("unexpected consultations dlq entries: %+v (err=%v)", conEntries, err)
	}

	// 2. Reception DLQ (referral_requested.v1)
	recDLQ, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable("reception.dlq_entries"),
		dlqpostgres.WithArchiveTable("reception.dlq_archive"),
	)
	if err != nil {
		t.Fatalf("rec dlqpostgres.New: %v", err)
	}
	recMW := recsub.NewDLQMiddleware(h.pools.ReceptionWorker, recDLQ, "reception.referral_requested.v1", conpublic.TopicReferralRequestedV1, 3)
	recHandler := recMW(func(msg *message.Message) ([]*message.Message, error) {
		return nil, h.referralSub.Handle(msg)
	})
	p2 := newUUID()
	badRec := message.NewMessage(newUUID(), []byte(`{"bad_referral":true}`))
	badRec.Metadata.Set("patient_id", p2)
	badRec.SetContext(ctx)
	if _, err := recHandler(badRec); err != nil {
		t.Fatalf("reception dlq middleware returned error: %v", err)
	}
	recEntries, err := recDLQ.List(ctx, h.pools.ReceptionWorker, dlq.ListFilter{Limit: 10})
	if err != nil || len(recEntries) != 1 || !strings.Contains(string(recEntries[0].Payload), "bad_referral") || recEntries[0].SubjectID != p2 {
		t.Fatalf("unexpected reception dlq entries: %+v (err=%v)", recEntries, err)
	}
}

func TestUntracedDLQMIMEHeadersAndContextExemptions(t *testing.T) {
	h := newTestHarness(t, false)
	ctx := context.Background()

	conDLQ, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable("consultations.dlq_entries"),
		dlqpostgres.WithArchiveTable("consultations.dlq_archive"),
	)
	if err != nil {
		t.Fatalf("con dlqpostgres.New: %v", err)
	}
	recDLQ, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable("reception.dlq_entries"),
		dlqpostgres.WithArchiveTable("reception.dlq_archive"),
	)
	if err != nil {
		t.Fatalf("rec dlqpostgres.New: %v", err)
	}

	conMW := consub.NewDLQMiddleware(h.pools.ConsultationsWorker, conDLQ, "consultations.patient_erased.v1", recpublic.TopicPatientErasedV1, 3)
	recMW := recsub.NewDLQMiddleware(h.pools.ReceptionWorker, recDLQ, "reception.referral_requested.v1", conpublic.TopicReferralRequestedV1, 3)

	// 1. MIME-canonicalized "Patient_id" header must still populate SubjectID in BOTH BCs.
	p1, p2 := newUUID(), newUUID()
	m1 := message.NewMessage(newUUID(), []byte(`poison-con`))
	m1.Metadata.Set("Patient_id", p1)
	m1.SetContext(ctx)
	if _, err := conMW(func(msg *message.Message) ([]*message.Message, error) {
		return nil, h.erasedSub.Handle(msg)
	})(m1); err != nil {
		t.Fatalf("consultations dlq middleware returned error: %v", err)
	}
	conEntries, err := conDLQ.List(ctx, h.pools.ConsultationsWorker, dlq.ListFilter{Limit: 10})
	if err != nil || len(conEntries) != 1 || conEntries[0].SubjectID != p1 {
		t.Fatalf("expected consultations dlq subject_id %q from Patient_id header, got %+v (err=%v)", p1, conEntries, err)
	}

	m2 := message.NewMessage(newUUID(), []byte(`poison-rec`))
	m2.Metadata.Set("Patient_id", p2)
	m2.SetContext(ctx)
	if _, err := recMW(func(msg *message.Message) ([]*message.Message, error) {
		return nil, h.referralSub.Handle(msg)
	})(m2); err != nil {
		t.Fatalf("reception dlq middleware returned error: %v", err)
	}
	recEntries, err := recDLQ.List(ctx, h.pools.ReceptionWorker, dlq.ListFilter{Limit: 10})
	if err != nil || len(recEntries) != 1 || recEntries[0].SubjectID != p2 {
		t.Fatalf("expected reception dlq subject_id %q from Patient_id header, got %+v (err=%v)", p2, recEntries, err)
	}

	// 2. context.Canceled and context.DeadlineExceeded must bypass dead-lettering in BOTH BCs.
	for _, wantErr := range []error{context.Canceled, context.DeadlineExceeded} {
		cm := message.NewMessage(newUUID(), []byte(`ctx-err-con`))
		cm.SetContext(ctx)
		if _, err := conMW(func(*message.Message) ([]*message.Message, error) {
			return nil, wantErr
		})(cm); !errors.Is(err, wantErr) {
			t.Fatalf("consultations dlq swallowed %v, got %v", wantErr, err)
		}
		rm := message.NewMessage(newUUID(), []byte(`ctx-err-rec`))
		rm.SetContext(ctx)
		if _, err := recMW(func(*message.Message) ([]*message.Message, error) {
			return nil, wantErr
		})(rm); !errors.Is(err, wantErr) {
			t.Fatalf("reception dlq swallowed %v, got %v", wantErr, err)
		}
	}

	// Confirm still strictly 1 entry per schema (no ctx errors recorded).
	if entries, err := conDLQ.List(ctx, h.pools.ConsultationsWorker, dlq.ListFilter{Limit: 10}); err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 consultations dlq entry after ctx exemptions, got %d (err=%v)", len(entries), err)
	}
	if entries, err := recDLQ.List(ctx, h.pools.ReceptionWorker, dlq.ListFilter{Limit: 10}); err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 reception dlq entry after ctx exemptions, got %d (err=%v)", len(entries), err)
	}
}

func mustRegister(t *testing.T, h *testHarness, ctx context.Context, patientID, phone string, now time.Time) {
	t.Helper()
	if err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.RegisterPatient{
		PatientId: patientID, FullName: "Patient " + phone, DateOfBirth: "1990-01-01",
		ContactPhone: phone, RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("RegisterPatient: %v", err)
	}
}

func mustCheckIn(t *testing.T, h *testHarness, ctx context.Context, qID, pID, day, prio string, now time.Time) {
	t.Helper()
	if err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CheckInPatient{
		QueueEntryId: qID, PatientId: pID, ClinicDay: day, Priority: prio, CheckedInAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("CheckInPatient: %v", err)
	}
}

func mustFindConsultationID(t *testing.T, h *testHarness, ctx context.Context, qID string) string {
	t.Helper()
	list, err := query.Execute[*consultationsqueriesv1.ConsultationSummaryList](ctx, h.queryBus, &consultationsqueriesv1.ListConsultationSummaries{
		QueueEntryId: &qID, Limit: 10,
	})
	if err != nil || len(list.GetItems()) != 1 {
		t.Fatalf("expected 1 consultation for queue entry %s, got %+v (err=%v)", qID, list, err)
	}
	return list.GetItems()[0].GetConsultationId()
}

func mustStart(t *testing.T, h *testHarness, ctx context.Context, cID string, now time.Time) {
	t.Helper()
	if err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.StartConsultation{
		ConsultationId: cID, ClinicianId: "dr-1", StartedAt: timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("StartConsultation: %v", err)
	}
}

func mustNote(t *testing.T, h *testHarness, ctx context.Context, cID, text string, now time.Time) {
	t.Helper()
	if err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.RecordConsultationNote{
		ConsultationId: cID, NoteId: newUUID(), ClinicianId: "dr-1", NoteText: text, RecordedAt: timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("RecordConsultationNote: %v", err)
	}
}

func mustOutcome(t *testing.T, h *testHarness, ctx context.Context, cID, code string, summary *string, now time.Time) {
	t.Helper()
	if err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.RecordConsultationOutcome{
		ConsultationId: cID, ClinicianId: "dr-1", OutcomeCode: code, OutcomeSummary: summary, RecordedAt: timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("RecordConsultationOutcome: %v", err)
	}
}

func mustComplete(t *testing.T, h *testHarness, ctx context.Context, cID string, refSpec, refNotes *string, now time.Time) {
	t.Helper()
	if err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.CompleteConsultation{
		ConsultationId: cID, ClinicianId: "dr-1", CompletedAt: timestamppb.New(now.Add(3 * time.Minute)),
		ReferralSpecialty: refSpec, ReferralNotes: refNotes,
	}); err != nil {
		t.Fatalf("CompleteConsultation: %v", err)
	}
}
