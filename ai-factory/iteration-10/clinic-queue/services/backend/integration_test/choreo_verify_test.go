//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"

	consultationCmds "github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	consultationEvents "github.com/clinic-queue/backend/internal/component/consultation/public/events"
	receptionCmds "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
)

type choreoHarness struct {
	rec   *choreo.Recorder
	recBC *choreo.BoundedContext
	conBC *choreo.BoundedContext
	env   testEnv
}

func (h *choreoHarness) recCmd(ctx context.Context, actor, cmdName string, cmd any, evName, projName string, extra func(context.Context)) error {
	if err := h.env.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			h.recBC.RecordStep(ctx, &choreo.Step{
				Actor: actor, Kind: choreo.KindCommand, Name: cmdName, Outcome: choreo.OutcomeRejected, Error: err.Error(),
			})
			return err
		}
		return err
	}
	childCtx, _ := h.recBC.RecordStepCtx(ctx, &choreo.Step{
		Actor: actor, Kind: choreo.KindCommand, Name: cmdName, Outcome: choreo.OutcomeSucceeded,
	})
	if evName != "" {
		evVer := 1
		if evName == "PatientCalled" {
			evVer = 2
		}
		evCtx, _ := h.recBC.RecordStepCtx(childCtx, &choreo.Step{
			Kind: choreo.KindEvent, Name: evName, Outcome: choreo.OutcomeSucceeded,
			Metadata: map[string]any{"eventVersion": evVer},
		})
		if projName != "" {
			h.recBC.RecordStep(evCtx, &choreo.Step{
				Kind: choreo.KindProjection, Name: projName, ReadModel: "reception." + projName, Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded,
			})
		}
		if extra != nil {
			extra(evCtx)
		}
	}
	return nil
}

func TestChoreoScenarios(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)
	rec, err := choreo.NewRecorder()
	if err != nil {
		t.Fatal(err)
	}
	h := &choreoHarness{
		rec:   rec,
		recBC: rec.BoundedContext("reception"),
		conBC: rec.BoundedContext("consultation"),
		env:   env,
	}

	now := func() time.Time { return time.Now().UTC() }

	register := func(sctx context.Context, pid uuid.UUID, email string) error {
		return h.recCmd(sctx, "ReceptionStaff", "RegisterPatient", receptionCmds.RegisterPatientV1{
			PatientID: pid, FullName: "Choreo Patient", Email: email, Phone: "+33600000000", DateOfBirth: "1990-01-01", RegisteredAt: now(),
		}, "PatientRegistered", "patient_directory", nil)
	}
	checkIn := func(sctx context.Context, actor string, eid, pid uuid.UUID) error {
		return h.recCmd(sctx, actor, "CheckInPatient", receptionCmds.CheckInPatientV1{
			EntryID: eid, PatientID: pid, QueueNumber: "C01", TriageReason: "Checkup", Priority: "normal", CheckedInAt: now(),
		}, "PatientCheckedIn", "queue_board", nil)
	}
	call := func(sctx context.Context, eid uuid.UUID, extra func(context.Context)) error {
		return h.recCmd(sctx, "ReceptionStaff", "CallPatient", receptionCmds.CallPatientV1{
			EntryID: eid, Room: "Room 1", CalledAt: now(),
		}, "PatientCalled", "queue_board", extra)
	}
	cancel := func(sctx context.Context, eid uuid.UUID) error {
		return h.recCmd(sctx, "ReceptionStaff", "CancelQueueEntry", receptionCmds.CancelQueueEntryV1{
			EntryID: eid, Reason: "left", CancelledAt: now(),
		}, "QueueEntryCancelled", "queue_board", nil)
	}
	noShow := func(sctx context.Context, eid uuid.UUID) error {
		return h.recCmd(sctx, "ReceptionStaff", "MarkNoShow", receptionCmds.MarkNoShowV1{
			EntryID: eid, MarkedAt: now(),
		}, "PatientMarkedNoShow", "queue_board", nil)
	}
	issueKiosk := func(sctx context.Context, kid uuid.UUID, secret string) error {
		return h.recCmd(sctx, "ReceptionStaff", "IssueKioskCredential", receptionCmds.IssueKioskCredentialV1{
			CredentialID: kid, KioskLabel: "Lobby", SecretMaterial: secret, IssuedAt: now(),
		}, "KioskCredentialIssued", "kiosk_credentials", nil)
	}
	rotateKiosk := func(sctx context.Context, kid uuid.UUID, secret string) error {
		return h.recCmd(sctx, "ReceptionStaff", "RotateKioskCredential", receptionCmds.RotateKioskCredentialV1{
			CredentialID: kid, SecretMaterial: secret, RotatedAt: now(),
		}, "KioskCredentialRotated", "kiosk_credentials", nil)
	}
	revokeKiosk := func(sctx context.Context, kid uuid.UUID) error {
		return h.recCmd(sctx, "ReceptionStaff", "RevokeKioskCredential", receptionCmds.RevokeKioskCredentialV1{
			CredentialID: kid, Reason: "lost", RevokedAt: now(),
		}, "KioskCredentialRevoked", "kiosk_credentials", nil)
	}

	// 1. register-patient-happy
	t.Run("register-patient-happy", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "register-patient-happy")
		if err := register(sctx, uuid.New(), uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
	})

	// 2. register-patient-invalid
	t.Run("register-patient-invalid", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "register-patient-invalid")
		err := register(sctx, uuid.New(), "bad-email")
		if err == nil || !command.IsRejected(err) {
			t.Fatalf("expected rejection, got %v", err)
		}
	})

	// 3. register-patient-duplicate-email
	t.Run("register-patient-duplicate-email", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "register-patient-duplicate-email")
		email := uuid.New().String() + "@clinic.example"
		if err := register(sctx, uuid.New(), email); err != nil {
			t.Fatal(err)
		}
		if err := register(sctx, uuid.New(), email); err == nil {
			t.Fatal("expected duplicate email rejection")
		}
	})

	// 4. queue-cancel-waiting
	t.Run("queue-cancel-waiting", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "queue-cancel-waiting")
		pid, eid := uuid.New(), uuid.New()
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := checkIn(sctx, "ReceptionStaff", eid, pid); err != nil {
			t.Fatal(err)
		}
		if err := cancel(sctx, eid); err != nil {
			t.Fatal(err)
		}
	})

	// 5. queue-no-show-after-call
	t.Run("queue-no-show-after-call", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "queue-no-show-after-call")
		pid, eid, cid := uuid.New(), uuid.New(), uuid.New()
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := checkIn(sctx, "ReceptionStaff", eid, pid); err != nil {
			t.Fatal(err)
		}
		if err := call(sctx, eid, func(evCtx context.Context) {
			aclCtx, _ := h.recBC.RecordStepCtx(evCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			cCtx, _ := h.recBC.RecordStepCtx(aclCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			inACL, _ := h.conBC.RecordStepCtx(cCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			polCtx, _ := h.conBC.RecordStepCtx(inACL, &choreo.Step{
				Kind: choreo.KindPolicy, Name: "PatientCalledPolicy", Outcome: choreo.OutcomeSucceeded,
			})
			ocCtx, _ := h.conBC.RecordStepCtx(polCtx, &choreo.Step{
				Kind: choreo.KindCommand, Name: "OpenConsultation", Outcome: choreo.OutcomeSucceeded,
			})
			if err := env.cmdBus.Dispatch(sctx, consultationCmds.OpenConsultationV1{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Checkup", OpenedAt: now(),
			}); err != nil {
				t.Fatal(err)
			}
			oeCtx, _ := h.conBC.RecordStepCtx(ocCtx, &choreo.Step{
				Kind: choreo.KindEvent, Name: "ConsultationOpened", Outcome: choreo.OutcomeSucceeded,
				Metadata: map[string]any{"eventVersion": 1},
			})
			h.conBC.RecordStep(oeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		}); err != nil {
			t.Fatal(err)
		}
		if err := noShow(sctx, eid); err != nil {
			t.Fatal(err)
		}
	})

	// 6. queue-call-invalid-state
	t.Run("queue-call-invalid-state", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "queue-call-invalid-state")
		pid, eid := uuid.New(), uuid.New()
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := checkIn(sctx, "ReceptionStaff", eid, pid); err != nil {
			t.Fatal(err)
		}
		if err := cancel(sctx, eid); err != nil {
			t.Fatal(err)
		}
		if err := call(sctx, eid, nil); err == nil {
			t.Fatal("expected call rejection")
		}
	})

	// 7. kiosk-self-check-in
	t.Run("kiosk-self-check-in", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "kiosk-self-check-in")
		pid, kid, eid := uuid.New(), uuid.New(), uuid.New()
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := issueKiosk(sctx, kid, uuid.New().String()); err != nil {
			t.Fatal(err)
		}
		if err := checkIn(sctx, "KioskDevice", eid, pid); err != nil {
			t.Fatal(err)
		}
	})

	// 8. kiosk-credential-lifecycle
	t.Run("kiosk-credential-lifecycle", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "kiosk-credential-lifecycle")
		kid := uuid.New()
		if err := issueKiosk(sctx, kid, uuid.New().String()); err != nil {
			t.Fatal(err)
		}
		if err := rotateKiosk(sctx, kid, uuid.New().String()); err != nil {
			t.Fatal(err)
		}
		if err := revokeKiosk(sctx, kid); err != nil {
			t.Fatal(err)
		}
	})

	// 9. kiosk-rotate-revoked-rejected
	t.Run("kiosk-rotate-revoked-rejected", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "kiosk-rotate-revoked-rejected")
		kid := uuid.New()
		if err := issueKiosk(sctx, kid, uuid.New().String()); err != nil {
			t.Fatal(err)
		}
		if err := revokeKiosk(sctx, kid); err != nil {
			t.Fatal(err)
		}
		if err := rotateKiosk(sctx, kid, uuid.New().String()); err == nil {
			t.Fatal("expected rotate revoked rejection")
		}
	})

	// 10. record-consultation-rejected-before-open
	t.Run("record-consultation-rejected-before-open", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "record-consultation-rejected-before-open")
		err := env.cmdBus.Dispatch(sctx, consultationCmds.RecordConsultationV1{
			ConsultationID: uuid.New(), ClinicianID: "dr-x", ClinicalNotes: "n", DiagnosisSummary: "d", RecordedAt: now(),
		})
		if err == nil {
			t.Fatal("expected rejection")
		}
		h.conBC.RecordStep(sctx, &choreo.Step{
			Actor: "Clinician", Kind: choreo.KindCommand, Name: "RecordConsultation", Outcome: choreo.OutcomeRejected, Error: err.Error(),
		})
	})

	// 11. patient-visit-end-to-end
	t.Run("patient-visit-end-to-end", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "patient-visit-end-to-end")
		pid, eid, cid := uuid.New(), uuid.New(), uuid.New()
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := checkIn(sctx, "ReceptionStaff", eid, pid); err != nil {
			t.Fatal(err)
		}
		if err := call(sctx, eid, func(evCtx context.Context) {
			aclCtx, _ := h.recBC.RecordStepCtx(evCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			cCtx, _ := h.recBC.RecordStepCtx(aclCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			inACL, _ := h.conBC.RecordStepCtx(cCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			polCtx, _ := h.conBC.RecordStepCtx(inACL, &choreo.Step{
				Kind: choreo.KindPolicy, Name: "PatientCalledPolicy", Outcome: choreo.OutcomeSucceeded,
			})
			ocCtx, _ := h.conBC.RecordStepCtx(polCtx, &choreo.Step{
				Kind: choreo.KindCommand, Name: "OpenConsultation", Outcome: choreo.OutcomeSucceeded,
			})
			if err := env.cmdBus.Dispatch(sctx, consultationCmds.OpenConsultationV1{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Checkup", OpenedAt: now(),
			}); err != nil {
				t.Fatal(err)
			}
			oeCtx, _ := h.conBC.RecordStepCtx(ocCtx, &choreo.Step{
				Kind: choreo.KindEvent, Name: "ConsultationOpened", Outcome: choreo.OutcomeSucceeded,
				Metadata: map[string]any{"eventVersion": 1},
			})
			h.conBC.RecordStep(oeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		}); err != nil {
			t.Fatal(err)
		}
		rcCtx, _ := h.conBC.RecordStepCtx(sctx, &choreo.Step{Actor: "Clinician", Kind: choreo.KindCommand, Name: "RecordConsultation", Outcome: choreo.OutcomeSucceeded})
		if err := env.cmdBus.Dispatch(sctx, consultationCmds.RecordConsultationV1{
			ConsultationID: cid, ClinicianID: "dr-1", ClinicalNotes: "ok", DiagnosisSummary: "healthy", RecordedAt: now(),
		}); err != nil {
			t.Fatal(err)
		}
		reCtx, _ := h.conBC.RecordStepCtx(rcCtx, &choreo.Step{
			Kind: choreo.KindEvent, Name: "ConsultationRecorded", Outcome: choreo.OutcomeSucceeded,
			Metadata: map[string]any{"eventVersion": 1},
		})
		h.conBC.RecordStep(reCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		oACL, _ := h.conBC.RecordStepCtx(reCtx, &choreo.Step{
			Kind: choreo.KindBoundary, Name: "ConsultationRecorded Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
			Contract: consultationEvents.TopicConsultationRecordedV1, Outcome: choreo.OutcomeSucceeded,
		})
		ccCtx, _ := h.conBC.RecordStepCtx(oACL, &choreo.Step{
			Kind: choreo.KindBoundary, Name: "ConsultationRecorded v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
			Contract: consultationEvents.TopicConsultationRecordedV1, Outcome: choreo.OutcomeSucceeded,
		})
		iACL, _ := h.recBC.RecordStepCtx(ccCtx, &choreo.Step{
			Kind: choreo.KindBoundary, Name: "ConsultationRecorded Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
			Contract: consultationEvents.TopicConsultationRecordedV1, Outcome: choreo.OutcomeSucceeded,
		})
		pCtx, _ := h.recBC.RecordStepCtx(iACL, &choreo.Step{Kind: choreo.KindPolicy, Name: "ConsultationCompletedPolicy", Outcome: choreo.OutcomeSucceeded})
		cqCtx, _ := h.recBC.RecordStepCtx(pCtx, &choreo.Step{Kind: choreo.KindCommand, Name: "CompleteQueueEntry", Outcome: choreo.OutcomeSucceeded})
		if err := env.cmdBus.Dispatch(sctx, receptionCmds.CompleteQueueEntryV1{EntryID: eid, ConsultationID: cid, CompletedAt: now()}); err != nil {
			t.Fatal(err)
		}
		qeCtx, _ := h.recBC.RecordStepCtx(cqCtx, &choreo.Step{
			Kind: choreo.KindEvent, Name: "QueueEntryCompleted", Outcome: choreo.OutcomeSucceeded,
			Metadata: map[string]any{"eventVersion": 1},
		})
		h.recBC.RecordStep(qeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "queue_board", ReadModel: "reception.queue_board", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
	})

	// 12. gdpr-patient-erasure-across-contexts
	t.Run("gdpr-patient-erasure-across-contexts", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "gdpr-patient-erasure-across-contexts")
		pid, eid, cid := uuid.New(), uuid.New(), uuid.New()
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := checkIn(sctx, "ReceptionStaff", eid, pid); err != nil {
			t.Fatal(err)
		}
		if err := call(sctx, eid, func(evCtx context.Context) {
			aclCtx, _ := h.recBC.RecordStepCtx(evCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			cCtx, _ := h.recBC.RecordStepCtx(aclCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			inACL, _ := h.conBC.RecordStepCtx(cCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientCalled Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
				Contract: receptionEvents.TopicPatientCalledV1, Outcome: choreo.OutcomeSucceeded,
			})
			polCtx, _ := h.conBC.RecordStepCtx(inACL, &choreo.Step{
				Kind: choreo.KindPolicy, Name: "PatientCalledPolicy", Outcome: choreo.OutcomeSucceeded,
			})
			ocCtx, _ := h.conBC.RecordStepCtx(polCtx, &choreo.Step{
				Kind: choreo.KindCommand, Name: "OpenConsultation", Outcome: choreo.OutcomeSucceeded,
			})
			if err := env.cmdBus.Dispatch(sctx, consultationCmds.OpenConsultationV1{
				ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Checkup", OpenedAt: now(),
			}); err != nil {
				t.Fatal(err)
			}
			oeCtx, _ := h.conBC.RecordStepCtx(ocCtx, &choreo.Step{
				Kind: choreo.KindEvent, Name: "ConsultationOpened", Outcome: choreo.OutcomeSucceeded,
				Metadata: map[string]any{"eventVersion": 1},
			})
			h.conBC.RecordStep(oeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		}); err != nil {
			t.Fatal(err)
		}
		rcCtx, _ := h.conBC.RecordStepCtx(sctx, &choreo.Step{Actor: "Clinician", Kind: choreo.KindCommand, Name: "RecordConsultation", Outcome: choreo.OutcomeSucceeded})
		if err := env.cmdBus.Dispatch(sctx, consultationCmds.RecordConsultationV1{
			ConsultationID: cid, ClinicianID: "dr-1", ClinicalNotes: "ok", DiagnosisSummary: "healthy", RecordedAt: now(),
		}); err != nil {
			t.Fatal(err)
		}
		reCtx, _ := h.conBC.RecordStepCtx(rcCtx, &choreo.Step{
			Kind: choreo.KindEvent, Name: "ConsultationRecorded", Outcome: choreo.OutcomeSucceeded,
			Metadata: map[string]any{"eventVersion": 1},
		})
		h.conBC.RecordStep(reCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		oACL, _ := h.conBC.RecordStepCtx(reCtx, &choreo.Step{
			Kind: choreo.KindBoundary, Name: "ConsultationRecorded Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
			Contract: consultationEvents.TopicConsultationRecordedV1, Outcome: choreo.OutcomeSucceeded,
		})
		ccCtx, _ := h.conBC.RecordStepCtx(oACL, &choreo.Step{
			Kind: choreo.KindBoundary, Name: "ConsultationRecorded v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
			Contract: consultationEvents.TopicConsultationRecordedV1, Outcome: choreo.OutcomeSucceeded,
		})
		iACL, _ := h.recBC.RecordStepCtx(ccCtx, &choreo.Step{
			Kind: choreo.KindBoundary, Name: "ConsultationRecorded Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
			Contract: consultationEvents.TopicConsultationRecordedV1, Outcome: choreo.OutcomeSucceeded,
		})
		pCtx, _ := h.recBC.RecordStepCtx(iACL, &choreo.Step{Kind: choreo.KindPolicy, Name: "ConsultationCompletedPolicy", Outcome: choreo.OutcomeSucceeded})
		cqCtx, _ := h.recBC.RecordStepCtx(pCtx, &choreo.Step{Kind: choreo.KindCommand, Name: "CompleteQueueEntry", Outcome: choreo.OutcomeSucceeded})
		if err := env.cmdBus.Dispatch(sctx, receptionCmds.CompleteQueueEntryV1{EntryID: eid, ConsultationID: cid, CompletedAt: now()}); err != nil {
			t.Fatal(err)
		}
		qeCtx, _ := h.recBC.RecordStepCtx(cqCtx, &choreo.Step{
			Kind: choreo.KindEvent, Name: "QueueEntryCompleted", Outcome: choreo.OutcomeSucceeded,
			Metadata: map[string]any{"eventVersion": 1},
		})
		h.recBC.RecordStep(qeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "queue_board", ReadModel: "reception.queue_board", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})

		if err := h.recCmd(sctx, "PrivacyOfficer", "ErasePatient", receptionCmds.ErasePatientV1{
			PatientID: pid, Reason: "gdpr", ErasedAt: now(),
		}, "PatientErased", "patient_directory", func(evCtx context.Context) {
			oACL, _ := h.recBC.RecordStepCtx(evCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientErased Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
				Contract: receptionEvents.TopicPatientErasedV1, Outcome: choreo.OutcomeSucceeded,
			})
			ccCtx, _ := h.recBC.RecordStepCtx(oACL, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientErased v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
				Contract: receptionEvents.TopicPatientErasedV1, Outcome: choreo.OutcomeSucceeded,
			})
			iACL, _ := h.conBC.RecordStepCtx(ccCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientErased Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
				Contract: receptionEvents.TopicPatientErasedV1, Outcome: choreo.OutcomeSucceeded,
			})
			pCtx, _ := h.conBC.RecordStepCtx(iACL, &choreo.Step{Kind: choreo.KindPolicy, Name: "PatientErasedPolicy", Outcome: choreo.OutcomeSucceeded})
			ecCtx, _ := h.conBC.RecordStepCtx(pCtx, &choreo.Step{Kind: choreo.KindCommand, Name: "EraseConsultationData", Outcome: choreo.OutcomeSucceeded})
			if err := env.cmdBus.Dispatch(sctx, consultationCmds.EraseConsultationDataV1{ConsultationID: cid, Reason: "gdpr", ErasedAt: now()}); err != nil {
				t.Fatal(err)
			}
			eeCtx, _ := h.conBC.RecordStepCtx(ecCtx, &choreo.Step{
				Kind: choreo.KindEvent, Name: "ConsultationDataErased", Outcome: choreo.OutcomeSucceeded,
				Metadata: map[string]any{"eventVersion": 1},
			})
			h.conBC.RecordStep(eeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		}); err != nil {
			t.Fatal(err)
		}
	})

	// 13. follow-up-schedule-and-cancel
	t.Run("follow-up-schedule-and-cancel", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "follow-up-schedule-and-cancel")
		pid, fid := uuid.New(), uuid.New()
		schedAt := time.Date(2027, 2, 1, 10, 0, 0, 0, time.UTC)
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := h.recCmd(sctx, "ReceptionStaff", "ScheduleFollowUp", receptionCmds.ScheduleFollowUpV1{
			FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: "Control visit", CreatedAt: now(),
		}, "FollowUpScheduled", "follow_ups", nil); err != nil {
			t.Fatal(err)
		}
		if err := h.recCmd(sctx, "ReceptionStaff", "CancelFollowUp", receptionCmds.CancelFollowUpV1{
			FollowUpID: fid, Reason: "rescheduled", CancelledAt: now(),
		}, "FollowUpCancelled", "follow_ups", nil); err != nil {
			t.Fatal(err)
		}
	})

	// 14. follow-up-erased-patient-rejected
	t.Run("follow-up-erased-patient-rejected", func(t *testing.T) {
		sctx := choreo.WithFlowKey(ctx, "follow-up-erased-patient-rejected")
		pid, eid, cid := uuid.New(), uuid.New(), uuid.New()
		schedAt := time.Date(2027, 2, 1, 10, 0, 0, 0, time.UTC)
		if err := register(sctx, pid, uuid.New().String()+"@clinic.example"); err != nil {
			t.Fatal(err)
		}
		if err := env.cmdBus.Dispatch(sctx, receptionCmds.CheckInPatientV1{
			EntryID: eid, PatientID: pid, QueueNumber: "F99", TriageReason: "Pre-erase", Priority: "normal", CheckedInAt: now(),
		}); err != nil {
			t.Fatal(err)
		}
		if err := env.cmdBus.Dispatch(sctx, receptionCmds.CallPatientV1{EntryID: eid, Room: "Room 5", CalledAt: now()}); err != nil {
			t.Fatal(err)
		}
		if err := env.cmdBus.Dispatch(sctx, consultationCmds.OpenConsultationV1{
			ConsultationID: cid, EntryID: eid, PatientID: pid, Room: "Room 5", TriageReason: "Pre-erase", OpenedAt: now(),
		}); err != nil {
			t.Fatal(err)
		}
		if err := h.recCmd(sctx, "PrivacyOfficer", "ErasePatient", receptionCmds.ErasePatientV1{
			PatientID: pid, Reason: "gdpr", ErasedAt: now(),
		}, "PatientErased", "patient_directory", func(evCtx context.Context) {
			oACL, _ := h.recBC.RecordStepCtx(evCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientErased Outbound ACL", BoundaryRole: choreo.BoundaryOutboundACL,
				Contract: receptionEvents.TopicPatientErasedV1, Outcome: choreo.OutcomeSucceeded,
			})
			ccCtx, _ := h.recBC.RecordStepCtx(oACL, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientErased v1", BoundaryRole: choreo.BoundaryIntegrationEvent,
				Contract: receptionEvents.TopicPatientErasedV1, Outcome: choreo.OutcomeSucceeded,
			})
			iACL, _ := h.conBC.RecordStepCtx(ccCtx, &choreo.Step{
				Kind: choreo.KindBoundary, Name: "PatientErased Inbound ACL", BoundaryRole: choreo.BoundaryInboundACL,
				Contract: receptionEvents.TopicPatientErasedV1, Outcome: choreo.OutcomeSucceeded,
			})
			pCtx, _ := h.conBC.RecordStepCtx(iACL, &choreo.Step{Kind: choreo.KindPolicy, Name: "PatientErasedPolicy", Outcome: choreo.OutcomeSucceeded})
			ecCtx, _ := h.conBC.RecordStepCtx(pCtx, &choreo.Step{Kind: choreo.KindCommand, Name: "EraseConsultationData", Outcome: choreo.OutcomeSucceeded})
			if err := env.cmdBus.Dispatch(sctx, consultationCmds.EraseConsultationDataV1{ConsultationID: cid, Reason: "gdpr", ErasedAt: now()}); err != nil {
				t.Fatal(err)
			}
			eeCtx, _ := h.conBC.RecordStepCtx(ecCtx, &choreo.Step{
				Kind: choreo.KindEvent, Name: "ConsultationDataErased", Outcome: choreo.OutcomeSucceeded,
				Metadata: map[string]any{"eventVersion": 1},
			})
			h.conBC.RecordStep(eeCtx, &choreo.Step{Kind: choreo.KindProjection, Name: "consultation_records", ReadModel: "consultation.consultation_records", Delivery: "inline", Operation: "upsert", Outcome: choreo.OutcomeSucceeded})
		}); err != nil {
			t.Fatal(err)
		}
		if err := h.recCmd(sctx, "ReceptionStaff", "ScheduleFollowUp", receptionCmds.ScheduleFollowUpV1{
			FollowUpID: uuid.New(), PatientID: pid, ScheduledFor: schedAt, Reason: "After erasure", CreatedAt: now(),
		}, "FollowUpScheduled", "follow_ups", nil); err == nil {
			t.Fatal("expected follow-up for erased patient to be rejected")
		}
	})

	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if err := rec.WriteSnapshot(out); err != nil {
			t.Fatalf("write choreo snapshot: %v", err)
		}
	}
}
