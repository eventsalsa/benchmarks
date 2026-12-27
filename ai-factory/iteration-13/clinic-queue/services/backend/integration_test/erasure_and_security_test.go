//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/dlq"
	"eventsalsa.dev/encryption"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	condomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	conpersistence "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	concommands "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	concommandsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v2"
	conqueries "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	conqueriesv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v2"
	recdomain "github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	recpersistence "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	reccommands "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	recqueries "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	recqueriesv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v2"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func TestCanarySecrecyAndErasurePreservation(t *testing.T) {
	ctx := context.Background()
	recCtx := actorCtx("", auth.RoleReceptionist, "rec-sec")
	cliCtx := actorCtx("", auth.RoleClinician, "cli-sec")
	poCtx := actorCtx("", auth.RolePrivacyOfficer, "po-sec")

	canaryName := "CANARY_NAME_" + uuid.New().String()[:8]
	canaryEmail := "canary-" + uuid.New().String()[:8] + "@example.invalid"
	canaryPhone := "+1-555-CANARY-" + uuid.New().String()[:4]
	canaryNote := "CANARY_NOTE_" + uuid.New().String()[:8]
	canarySummary := "CANARY_SUMMARY_" + uuid.New().String()[:8]
	canaryReferralNote := "CANARY_REF_NOTE_" + uuid.New().String()[:8]
	canarySecret := "CANARY_SECRET_" + uuid.New().String()[:8]

	pid := uuid.New().String()
	cid := uuid.New().String()
	qid := "q-sec-" + uuid.New().String()[:8]
	eid := uuid.New().String()
	sumPtr := canarySummary
	codePtr := "referred"
	specPtr := "cardiology"
	refNotePtr := canaryReferralNote

	if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
		PatientId: pid, FullName: canaryName, Email: canaryEmail, Phone: canaryPhone, DateOfBirth: "1988-08-08", RegisteredAt: tsNow(),
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	waitForPatientProfile(t, pid)

	if err := env.cmdBus.Dispatch(recCtx, &reccommands.IssueKioskCredential{
		CredentialId: cid, PatientId: pid, Secret: canarySecret, ExpiresAt: timestamppb.New(time.Now().UTC().Add(time.Hour)), IssuedAt: tsNow(),
	}); err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := env.cmdBus.Dispatch(recCtx, &reccommands.CheckInPatient{
		QueueId: qid, EntryId: eid, PatientId: pid, Priority: "urgent", CheckedInAt: tsNow(),
	}); err != nil {
		t.Fatalf("check-in: %v", err)
	}
	if err := env.cmdBus.Dispatch(recCtx, &reccommands.CallNextPatient{
		QueueId: qid, RoomCode: "R-99", CalledAt: tsNow(),
	}); err != nil {
		t.Fatalf("call-next: %v", err)
	}
	waitForConsultationStatus(t, eid, "pending")
	if err := env.cmdBus.Dispatch(cliCtx, &concommands.StartConsultation{
		ConsultationId: eid, ClinicianId: "cli-sec", StartedAt: tsNow(),
	}); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := env.cmdBus.Dispatch(cliCtx, &concommands.RecordConsultationNotes{
		ConsultationId: eid, ClinicalNotes: canaryNote, OutcomeCode: &codePtr, OutcomeSummary: &sumPtr, RecordedAt: tsNow(),
	}); err != nil {
		t.Fatalf("notes: %v", err)
	}
	if err := env.cmdBus.Dispatch(cliCtx, &concommandsv2.CompleteConsultation{
		ConsultationId: eid, OutcomeCode: &codePtr, ReferralSpecialty: &specPtr, ReferralNotes: &refNotePtr, CompletedAt: tsNow(),
	}); err != nil {
		t.Fatalf("complete: %v", err)
	}
	waitForQueueEntryStatus(t, qid, eid, "completed")

	// Assert ZERO plaintext canaries exist across DB tables before erasure.
	canaries := []string{canaryName, canaryEmail, canaryPhone, canaryNote, canarySummary, canaryReferralNote, canarySecret}
	scanQueries := []string{
		`SELECT count(*) FROM reception.events WHERE encode(payload, 'escape') LIKE $1`,
		`SELECT count(*) FROM reception.snapshots WHERE encode(payload, 'escape') LIKE $1`,
		`SELECT count(*) FROM reception.patient_directory t WHERE row_to_json(t)::text LIKE $1`,
		`SELECT count(*) FROM reception.kiosk_credentials t WHERE row_to_json(t)::text LIKE $1`,
		`SELECT count(*) FROM consultations.events WHERE encode(payload, 'escape') LIKE $1`,
		`SELECT count(*) FROM consultations.snapshots WHERE encode(payload, 'escape') LIKE $1`,
		`SELECT count(*) FROM consultations.patient_profiles t WHERE row_to_json(t)::text LIKE $1`,
		`SELECT count(*) FROM consultations.consultation_summaries t WHERE row_to_json(t)::text LIKE $1`,
	}
	for _, c := range canaries {
		pattern := "%" + c + "%"
		for _, sq := range scanQueries {
			var count int
			if err := env.adminPool.QueryRow(ctx, sq, pattern).Scan(&count); err != nil {
				t.Fatalf("scan query failed (%s): %v", sq, err)
			}
			if count != 0 {
				t.Fatalf("plaintext canary %q leaked in query %s (count=%d)", c, sq, count)
			}
		}
	}

	// Seed a DLQ entry for this patient and verify ErasePatient scrubs it inside the same tx!
	if _, err := env.recDLQ.Record(ctx, env.adminPool, dlq.NewEntry{
		Queue: "test_q", OriginalID: uuid.New().String(), SubjectID: pid, ErrorClass: "PermanentFailure", Payload: []byte("raw-" + canaryName),
	}); err != nil {
		t.Fatalf("seed dlq: %v", err)
	}
	if _, err := env.conDLQ.Record(ctx, env.adminPool, dlq.NewEntry{
		Queue: "test_q", OriginalID: uuid.New().String(), SubjectID: pid, ErrorClass: "PermanentFailure", Payload: []byte("raw-" + canaryNote),
	}); err != nil {
		t.Fatalf("seed con dlq: %v", err)
	}

	// Erase patient across both bounded contexts.
	if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
		PatientId: pid, Reason: "gdpr_canary_test", ErasedAt: tsNow(),
	}); err != nil {
		t.Fatalf("erase: %v", err)
	}
	waitForPatientErasedInConsultations(t, pid)

	// Verify DLQ payloads scrubbed in both schemas.
	for _, q := range []string{
		`SELECT count(*) FROM reception.dlq_entries WHERE subject_id = $1 AND payload IS NOT NULL`,
		`SELECT count(*) FROM consultations.dlq_entries WHERE subject_id = $1 AND payload IS NOT NULL`,
	} {
		var count int
		if err := env.adminPool.QueryRow(ctx, q, pid).Scan(&count); err != nil {
			t.Fatalf("check dlq scrub: %v", err)
		}
		if count != 0 {
			t.Fatalf("expected scrubbed DLQ payload for %s, got %d", q, count)
		}
	}

	// Verify non-personal queue and consultation history remained intact while PII is nil/NULL.
	pv, err := query.Execute[*recqueries.PatientView](ctx, env.queryBus, &recqueries.GetPatient{PatientId: pid})
	if err != nil || !pv.GetErased() || pv.FullName != nil || pv.Email != nil || pv.Phone != nil || pv.DateOfBirth != nil {
		t.Fatalf("expected scrubbed reception patient view, got err=%v v=%+v", err, pv)
	}
	qe, err := query.Execute[*recqueriesv2.QueueEntryView](ctx, env.queryBus, &recqueriesv2.GetQueueEntry{QueueId: qid, EntryId: eid})
	if err != nil || qe.GetStatus() != "completed" || qe.GetTicketNumber() != "U-001" || !qe.GetReferralRequested() || qe.GetReferralSpecialty() != "cardiology" {
		t.Fatalf("expected queue history with referral metadata intact after erasure, got err=%v qe=%+v", err, qe)
	}
	cv, err := query.Execute[*conqueriesv2.ConsultationView](ctx, env.queryBus, &conqueriesv2.GetConsultation{ConsultationId: eid})
	if err != nil || !cv.GetPatientErased() || cv.GetStatus() != "completed" || cv.GetOutcomeCode() != "referred" ||
		cv.GetTriagePriority() != "urgent" || cv.GetReferralSpecialty() != "cardiology" ||
		cv.ClinicalNotes != nil || cv.OutcomeSummary != nil || cv.ReferralNotes != nil {
		t.Fatalf("expected consultation history intact with scrubbed notes (incl referral_notes), got err=%v cv=%+v", err, cv)
	}
	var refNotesCT []byte
	if err := env.adminPool.QueryRow(ctx, `SELECT referral_notes_ct FROM consultations.consultation_summaries WHERE consultation_id = $1`, eid).Scan(&refNotesCT); err != nil {
		t.Fatalf("query referral_notes_ct: %v", err)
	}
	if refNotesCT != nil {
		t.Fatalf("expected referral_notes_ct scrubbed to NULL after erasure, got %d bytes", len(refNotesCT))
	}
	_ = (&conqueries.GetConsultation{})
	_ = (&recqueries.GetQueueEntry{})
}

func TestMalformedBrokerMessageLandsInDLQ(t *testing.T) {
	poisonID := "poison-" + uuid.New().String()[:8]
	msg := message.NewMessage(poisonID, []byte(`{"malformed":true,"marker":"`+poisonID+`"}`))
	// Intentionally omit canonical eventsalsa_* headers.
	if err := env.rawPub.Publish(recpublic.TopicPatientRegistered, msg); err != nil {
		t.Fatalf("publish malformed: %v", err)
	}
	waitUntil(t, "malformed message persisted in consultations.dlq_entries", 10*time.Second, func() bool {
		var count int
		err := env.adminPool.QueryRow(context.Background(),
			`SELECT count(*) FROM consultations.dlq_entries WHERE encode(payload, 'escape') LIKE $1 AND error_class = 'PermanentFailure'`,
			"%"+poisonID+"%",
		).Scan(&count)
		return err == nil && count == 1
	})
	_ = strings.TrimSpace
}

func TestConsecutiveHeaderlessPoisonMessagesAllPersistInDLQ(t *testing.T) {
	nc, err := nats.Connect(env.natsURL, nats.Timeout(5*time.Second))
	if err != nil {
		t.Fatalf("connect nats: %v", err)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		t.Fatalf("jetstream: %v", err)
	}

	tag := uuid.New().String()[:8]
	con1, con2 := "POISON-CON-1-"+tag, "POISON-CON-2-"+tag
	rec1, rec2 := "POISON-REC-1-"+tag, "POISON-REC-2-"+tag

	// Publish raw JetStream messages with NO headers and NO Watermill UUID.
	for _, m := range []struct{ subj, marker string }{
		{recpublic.TopicPatientRegistered, con1},
		{recpublic.TopicPatientRegistered, con2},
		{conpublic.TopicConsultationCompleted, rec1},
		{conpublic.TopicConsultationCompleted, rec2},
	} {
		if _, err := js.Publish(m.subj, []byte(`{"malformed":true,"marker":"`+m.marker+`"}`)); err != nil {
			t.Fatalf("publish %s: %v", m.marker, err)
		}
	}

	waitUntil(t, "both headerless poison messages in consultations.dlq_entries", 10*time.Second, func() bool {
		var count int
		err := env.adminPool.QueryRow(context.Background(),
			`SELECT count(*) FROM consultations.dlq_entries WHERE encode(payload, 'escape') LIKE $1 OR encode(payload, 'escape') LIKE $2`,
			"%"+con1+"%", "%"+con2+"%",
		).Scan(&count)
		return err == nil && count == 2
	})
	waitUntil(t, "both headerless poison messages in reception.dlq_entries", 10*time.Second, func() bool {
		var count int
		err := env.adminPool.QueryRow(context.Background(),
			`SELECT count(*) FROM reception.dlq_entries WHERE encode(payload, 'escape') LIKE $1 OR encode(payload, 'escape') LIKE $2`,
			"%"+rec1+"%", "%"+rec2+"%",
		).Scan(&count)
		return err == nil && count == 2
	})
}

func TestDecryptAndSnapshotsDistinguishTombstoneFromMissingKey(t *testing.T) {
	ctx := context.Background()
	conKS := encpostgres.NewStore(env.cryptoB.Envelope, encpostgres.Config{
		Schema: conpersistence.SchemaName,
		Table:  conpersistence.EncryptionKeysTable,
	})

	// 1. Missing (never created, NOT tombstoned) key MUST fail loudly.
	missingID := uuid.New().String()
	recSessions := reccrypto.NewSessionCache(env.cryptoB.Envelope)
	defer recSessions.Close()
	if _, err := reccrypto.DecryptString(ctx, reccrypto.CodecDeps{DBTX: env.adminPool, KeyStore: env.recKS, Sessions: recSessions}, missingID, "fake-ct", []byte("aad")); !errors.Is(err, encryption.ErrKeyNotFound) {
		t.Fatalf("reception DecryptString missing key: expected ErrKeyNotFound, got %v", err)
	}
	conSessions := concrypto.NewSessionCache(env.cryptoB.Envelope)
	defer conSessions.Close()
	if _, err := concrypto.DecryptString(ctx, concrypto.CodecDeps{DBTX: env.adminPool, KeyStore: conKS, Sessions: conSessions}, missingID, "fake-ct", []byte("aad")); !errors.Is(err, encryption.ErrKeyNotFound) {
		t.Fatalf("consultations DecryptString missing key: expected ErrKeyNotFound, got %v", err)
	}
	if _, err := concrypto.DecryptBytes(ctx, concrypto.CodecDeps{DBTX: env.adminPool, KeyStore: conKS, Sessions: conSessions}, missingID, []byte("fake-ct"), []byte("aad")); !errors.Is(err, encryption.ErrKeyNotFound) {
		t.Fatalf("consultations DecryptBytes (referral_notes) missing key: expected ErrKeyNotFound, got %v", err)
	}

	// Snapshot codecs MUST also fail loudly when key is missing without a tombstone.
	err := pgx.BeginFunc(ctx, env.adminPool, func(tx pgx.Tx) error {
		meta := snapshot.PayloadMeta{StreamType: "patient", StreamID: missingID, SchemaVersion: 1}
		wire, _ := json.Marshal(map[string]any{"id": missingID, "exists": true, "erased": false, "pii_cipher": []byte("ct")})
		if _, dErr := recpersistence.NewPatientSnapshotCodec(env.cryptoB.Envelope, env.recKS).Decode(ctx, tx, meta, wire); !errors.Is(dErr, encryption.ErrKeyNotFound) {
			t.Fatalf("patient snapshot missing key: expected ErrKeyNotFound, got %v", dErr)
		}
		if _, dErr := conpersistence.NewPatientRecordSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, meta, wire); !errors.Is(dErr, encryption.ErrKeyNotFound) {
			t.Fatalf("patient_record snapshot missing key: expected ErrKeyNotFound, got %v", dErr)
		}
		cWire, _ := json.Marshal(map[string]any{"id": "c-1", "exists": true, "patient_id": missingID, "notes_cipher": []byte("ct")})
		if _, dErr := conpersistence.NewConsultationSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, meta, cWire); !errors.Is(dErr, encryption.ErrKeyNotFound) {
			t.Fatalf("consultation snapshot missing key: expected ErrKeyNotFound, got %v", dErr)
		}
		refWire, _ := json.Marshal(map[string]any{"id": "c-1", "exists": true, "patient_id": missingID, "referral_notes_cipher": []byte("ct")})
		metaV2 := snapshot.PayloadMeta{StreamType: "consultation", StreamID: "c-1", SchemaVersion: 2}
		if _, dErr := conpersistence.NewConsultationSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, metaV2, refWire); !errors.Is(dErr, encryption.ErrKeyNotFound) {
			t.Fatalf("consultation snapshot referral_notes missing key: expected ErrKeyNotFound, got %v", dErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot missing-key tx: %v", err)
	}

	// 2. Destroyed (tombstoned) key MUST redact cleanly to zero value without error.
	erasedID := uuid.New().String()
	if err := env.recKS.DestroyKeys(ctx, env.adminPool, reccrypto.ScopePatientPII, erasedID); err != nil {
		t.Fatalf("destroy reception key: %v", err)
	}
	if err := conKS.DestroyKeys(ctx, env.adminPool, concrypto.ScopePatientData, erasedID); err != nil {
		t.Fatalf("destroy consultations key: %v", err)
	}
	if got, err := reccrypto.DecryptString(ctx, reccrypto.CodecDeps{DBTX: env.adminPool, KeyStore: env.recKS, Sessions: recSessions}, erasedID, "fake-ct", []byte("aad")); err != nil || got != "" {
		t.Fatalf("reception DecryptString tombstoned: got (%q, %v), want (\"\", nil)", got, err)
	}
	if got, err := concrypto.DecryptString(ctx, concrypto.CodecDeps{DBTX: env.adminPool, KeyStore: conKS, Sessions: conSessions}, erasedID, "fake-ct", []byte("aad")); err != nil || got != "" {
		t.Fatalf("consultations DecryptString tombstoned: got (%q, %v), want (\"\", nil)", got, err)
	}
	if got, err := concrypto.DecryptBytes(ctx, concrypto.CodecDeps{DBTX: env.adminPool, KeyStore: conKS, Sessions: conSessions}, erasedID, []byte("fake-ct"), []byte("aad")); err != nil || got != nil {
		t.Fatalf("consultations DecryptBytes (referral_notes) tombstoned: got (%v, %v), want (nil, nil)", got, err)
	}
	err = pgx.BeginFunc(ctx, env.adminPool, func(tx pgx.Tx) error {
		meta := snapshot.PayloadMeta{StreamType: "patient", StreamID: erasedID, SchemaVersion: 1}
		wire, _ := json.Marshal(map[string]any{"id": erasedID, "exists": true, "erased": false, "pii_cipher": []byte("ct")})
		if st, dErr := recpersistence.NewPatientSnapshotCodec(env.cryptoB.Envelope, env.recKS).Decode(ctx, tx, meta, wire); dErr != nil || st.FullName != "" {
			t.Fatalf("patient snapshot tombstoned: got (%+v, %v)", st, dErr)
		}
		if st, dErr := conpersistence.NewPatientRecordSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, meta, wire); dErr != nil || st.FullName != "" {
			t.Fatalf("patient_record snapshot tombstoned: got (%+v, %v)", st, dErr)
		}
		cWire, _ := json.Marshal(map[string]any{"id": "c-1", "exists": true, "patient_id": erasedID, "notes_cipher": []byte("ct")})
		if st, dErr := conpersistence.NewConsultationSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, meta, cWire); dErr != nil || st.ClinicalNotes != "" {
			t.Fatalf("consultation snapshot tombstoned: got (%+v, %v)", st, dErr)
		}
		refWire, _ := json.Marshal(map[string]any{"id": "c-1", "exists": true, "patient_id": erasedID, "referral_notes_cipher": []byte("ct")})
		metaV2 := snapshot.PayloadMeta{StreamType: "consultation", StreamID: "c-1", SchemaVersion: 2}
		if st, dErr := conpersistence.NewConsultationSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, metaV2, refWire); dErr != nil || st.ReferralNotes != "" {
			t.Fatalf("consultation snapshot referral_notes tombstoned: got (%+v, %v)", st, dErr)
		}
		_ = recdomain.InitialPatient
		_ = condomain.InitialPatientRecord
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot tombstoned tx: %v", err)
	}
}
