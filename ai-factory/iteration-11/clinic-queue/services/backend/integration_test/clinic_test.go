//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	consultdomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	consultpub "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	consultcmd "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consultq "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	receptionpub "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncmd "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionq "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
)

func testDBURL() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://clinic:clinic@127.0.0.1:18101/clinic_queue?sslmode=disable"
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestClinicQueuePostgresLifecycleAndErasure(t *testing.T) {
	ctx := context.Background()
	cfg := bootstrap.Config{
		Port:              "8080",
		DatabaseURL:       testDBURL(),
		NATSURL:           "nats://127.0.0.1:18102",
		KEKID:             "test-kek-v1",
		KEKKey:            []byte("0123456789abcdef0123456789abcdef"),
		HMACSecret:        []byte("fedcba9876543210fedcba9876543210"),
		ReceptionistToken: "rec-tok",
		ClinicianToken:    "cli-tok",
		DPOToken:          "dpo-tok",
	}

	app, err := bootstrap.Build(ctx, cfg, nil, bootstrap.Options{})
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	defer app.Close()

	// Clean tables for deterministic test run.
	for _, stmt := range []string{
		"TRUNCATE reception.events, reception.stream_heads, reception.snapshots, reception.patients, reception.kiosk_credentials, reception.queue_entries, reception.outbox_messages, reception.outbox_offsets",
		"TRUNCATE consultations.events, consultations.stream_heads, consultations.snapshots, consultations.consultations_summary, consultations.patient_consultation_index, consultations.outbox_messages, consultations.outbox_offsets",
		"TRUNCATE infrastructure.encryption_keys, infrastructure.encryption_keys_tombstones",
	} {
		if _, err := app.Pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("truncate %q failed: %v", stmt, err)
		}
	}

	now := time.Now().UTC()
	pid := uuid.New().String()
	credID := uuid.New().String()
	entryID := uuid.New().String()
	consultID := uuid.New()
	secretEmail := "integration.secret@example.org"
	secretName := "Grace Hopper Integration"
	secretPhone := "+15559876543"
	secretDOB := "1985-12-09"
	secretReason := "Acute migraine secret symptom"
	secretNotes := "Top secret clinical diagnosis note"

	// 1. Register patient.
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.RegisterPatient{
		PatientId:    pid,
		FullName:     secretName,
		Email:        secretEmail,
		Phone:        secretPhone,
		DateOfBirth:  secretDOB,
		RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("RegisterPatient failed: %v", err)
	}

	// Duplicate email must be rejected.
	err = app.ReceptionCmd.Dispatch(ctx, &receptioncmd.RegisterPatient{
		PatientId:    uuid.New().String(),
		FullName:     "Duplicate User",
		Email:        strings.ToUpper(secretEmail),
		Phone:        "+15550000000",
		DateOfBirth:  "1990-01-01",
		RegisteredAt: timestamppb.New(now),
	})
	if !command.IsRejected(err) {
		t.Fatalf("expected duplicate email rejection, got %v", err)
	}

	// 2. Issue, verify, revoke kiosk credential.
	rawSecret := "kiosk-secret-token-123"
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.IssueKioskCredential{
		PatientId:    pid,
		CredentialId: credID,
		TokenHash:    sha256Hex(rawSecret),
		IssuedAt:     timestamppb.New(now),
		ExpiresAt:    timestamppb.New(now.Add(time.Hour)),
	}); err != nil {
		t.Fatalf("IssueKioskCredential failed: %v", err)
	}
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.VerifyKioskCredential{
		PatientId:    pid,
		CredentialId: credID,
		TokenHash:    sha256Hex(rawSecret),
		VerifiedAt:   timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("VerifyKioskCredential failed: %v", err)
	}
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.RevokeKioskCredential{
		PatientId:    pid,
		CredentialId: credID,
		RevokedAt:    timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("RevokeKioskCredential failed: %v", err)
	}
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.VerifyKioskCredential{
		PatientId:    pid,
		CredentialId: credID,
		TokenHash:    sha256Hex(rawSecret),
		VerifiedAt:   timestamppb.New(now.Add(3 * time.Minute)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected revoked credential rejection, got %v", err)
	}

	// 3. Check in & call patient.
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.CheckInPatient{
		EntryId:        entryID,
		PatientId:      pid,
		ReasonForVisit: secretReason,
		CheckedInAt:    timestamppb.New(now),
	}); err != nil {
		t.Fatalf("CheckInPatient failed: %v", err)
	}
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.CallNextPatient{
		EntryId:  entryID,
		Room:     "Room 4",
		CalledAt: timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatalf("CallNextPatient failed: %v", err)
	}

	// 4. Prepare consultation, start, record encrypted notes, complete.
	eUUID, _ := uuid.Parse(entryID)
	pUUID, _ := uuid.Parse(pid)
	if err := app.ConsultCmd.Dispatch(ctx, consultdomain.PrepareConsultationCmd{
		ConsultationID: consultID,
		EntryID:        eUUID,
		PatientID:      pUUID,
		Room:           "Room 4",
		PreparedAt:     now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("PrepareConsultation failed: %v", err)
	}
	// Complete before start must fail.
	if err := app.ConsultCmd.Dispatch(ctx, &consultcmd.CompleteConsultation{
		ConsultationId: consultID.String(),
		Outcome:        "resolved",
		CompletedAt:    timestamppb.New(now.Add(2 * time.Minute)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected complete before start rejection, got %v", err)
	}
	if err := app.ConsultCmd.Dispatch(ctx, &consultcmd.StartConsultation{
		ConsultationId: consultID.String(),
		ClinicianId:    "dr-hopper",
		StartedAt:      timestamppb.New(now.Add(2 * time.Minute)),
	}); err != nil {
		t.Fatalf("StartConsultation failed: %v", err)
	}
	if err := app.ConsultCmd.Dispatch(ctx, &consultcmd.RecordConsultationNotes{
		ConsultationId: consultID.String(),
		Notes:          secretNotes,
		Outcome:        "follow_up",
		RecordedAt:     timestamppb.New(now.Add(3 * time.Minute)),
	}); err != nil {
		t.Fatalf("RecordConsultationNotes failed: %v", err)
	}
	if err := app.ConsultCmd.Dispatch(ctx, &consultcmd.CompleteConsultation{
		ConsultationId: consultID.String(),
		Outcome:        "follow_up",
		CompletedAt:    timestamppb.New(now.Add(4 * time.Minute)),
	}); err != nil {
		t.Fatalf("CompleteConsultation failed: %v", err)
	}

	// Verify decrypted reads BEFORE erasure.
	pView, err := query.Execute[*receptionq.PatientView](ctx, app.ReceptionQuery, &receptionq.GetPatient{PatientId: pid})
	if err != nil || pView.GetFullName() != secretName || pView.GetEmail() != secretEmail {
		t.Fatalf("unexpected pre-erasure patient view: %+v err=%v", pView, err)
	}
	cView, err := query.Execute[*consultq.ConsultationView](ctx, app.ConsultQuery, &consultq.GetConsultation{ConsultationId: consultID.String()})
	if err != nil || cView.GetNotes() != secretNotes {
		t.Fatalf("unexpected pre-erasure consultation view: %+v err=%v", cView, err)
	}

	// 5. Verify ZERO plaintext PII in PostgreSQL raw bytes across both schemas!
	needles := []string{secretEmail, secretName, secretPhone, secretDOB, secretReason, secretNotes, rawSecret}
	checks := []string{
		`SELECT coalesce(convert_from(payload, 'UTF8'), '') FROM reception.events`,
		`SELECT coalesce(convert_from(payload, 'UTF8'), '') FROM consultations.events`,
		`SELECT coalesce(convert_from(payload, 'UTF8'), '') FROM reception.outbox_messages`,
		`SELECT coalesce(convert_from(payload, 'UTF8'), '') FROM consultations.outbox_messages`,
		`SELECT coalesce(email_bidx, '') FROM reception.patients`,
		`SELECT coalesce(token_hash, '') FROM reception.kiosk_credentials`,
	}
	for _, sql := range checks {
		rows, err := app.Pool.Query(ctx, sql)
		if err != nil {
			t.Fatalf("scan %q failed: %v", sql, err)
		}
		for rows.Next() {
			var blob string
			if err := rows.Scan(&blob); err != nil {
				rows.Close()
				t.Fatalf("row scan failed: %v", err)
			}
			for _, n := range needles {
				if strings.Contains(strings.ToLower(blob), strings.ToLower(n)) {
					rows.Close()
					t.Fatalf("PLAINTEXT PII LEAK detected for %q in query %q", n, sql)
				}
			}
		}
		rows.Close()
	}

	// 6. Execute GDPR erasure in reception & consultations.
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.ErasePatientData{
		PatientId: pid,
		Reason:    "GDPR Art 17 request",
		ErasedAt:  timestamppb.New(now.Add(5 * time.Minute)),
	}); err != nil {
		t.Fatalf("ErasePatientData failed: %v", err)
	}
	if err := app.ConsultCmd.Dispatch(ctx, consultdomain.EraseConsultationPatientDataCmd{
		ConsultationID: consultID,
		ErasedAt:       now.Add(5 * time.Minute),
	}); err != nil {
		t.Fatalf("EraseConsultationPatientData failed: %v", err)
	}

	// Confirm post-erasure patient and history remain readable with redacted PII.
	pAfter, err := query.Execute[*receptionq.PatientView](ctx, app.ReceptionQuery, &receptionq.GetPatient{PatientId: pid})
	if err != nil || !pAfter.GetErased() || pAfter.GetFullName() != "" || pAfter.GetEmail() != "" || pAfter.GetPhone() != "" || pAfter.GetDateOfBirth() != "" {
		t.Fatalf("expected redacted erased patient, got %+v err=%v", pAfter, err)
	}
	qAfter, err := query.Execute[*receptionq.QueueEntryView](ctx, app.ReceptionQuery, &receptionq.GetQueueEntry{EntryId: entryID})
	if err != nil || qAfter.GetTicketNumber() == 0 || qAfter.GetReasonForVisit() != "" {
		t.Fatalf("expected intact queue history with redacted reason, got %+v err=%v", qAfter, err)
	}
	cAfter, err := query.Execute[*consultq.ConsultationView](ctx, app.ConsultQuery, &consultq.GetConsultation{ConsultationId: consultID.String()})
	if err != nil || !cAfter.GetPatientDataErased() || cAfter.GetNotes() != "" || cAfter.GetOutcome() != "follow_up" {
		t.Fatalf("expected intact consultation history with redacted notes, got %+v err=%v", cAfter, err)
	}

	// Confirm post-erasure writes are rejected permanently.
	if err := app.ReceptionCmd.Dispatch(ctx, &receptioncmd.CheckInPatient{
		EntryId:        uuid.New().String(),
		PatientId:      pid,
		ReasonForVisit: "should fail",
		CheckedInAt:    timestamppb.New(now.Add(6 * time.Minute)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected post-erasure check-in rejection, got %v", err)
	}
	if err := app.ConsultCmd.Dispatch(ctx, &consultcmd.RecordConsultationNotes{
		ConsultationId: consultID.String(),
		Notes:          "should fail",
		RecordedAt:     timestamppb.New(now.Add(6 * time.Minute)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected post-erasure notes rejection, got %v", err)
	}

	var _ = receptionpub.ErrPatientErased
	var _ = consultpub.ErrPatientErased
}
