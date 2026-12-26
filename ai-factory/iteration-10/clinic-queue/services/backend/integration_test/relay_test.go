//go:build integration

package integration_test

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	consultationPersist "github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
	consultationReactors "github.com/clinic-queue/backend/internal/component/consultation/infra/reactors"
	consultationSubs "github.com/clinic-queue/backend/internal/component/consultation/infra/subscribers"
	consultationCmds "github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	consultationEvents "github.com/clinic-queue/backend/internal/component/consultation/public/events"
	consultationQueries "github.com/clinic-queue/backend/internal/component/consultation/public/queries"
	receptionDomain "github.com/clinic-queue/backend/internal/component/reception/domain"
	receptionPersist "github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	receptionReactors "github.com/clinic-queue/backend/internal/component/reception/infra/reactors"
	receptionSubs "github.com/clinic-queue/backend/internal/component/reception/infra/subscribers"
	receptionCmds "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
)

type capturePublisher struct {
	mu   sync.Mutex
	msgs map[string][]*message.Message
}

func (p *capturePublisher) Publish(topic string, messages ...*message.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.msgs == nil {
		p.msgs = make(map[string][]*message.Message)
	}
	p.msgs[topic] = append(p.msgs[topic], messages...)
	return nil
}

func (p *capturePublisher) Close() error { return nil }

func TestRealRelayAndInboundACLRoundTrip(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)
	pub := &capturePublisher{}

	pid := uuid.New()
	eid := uuid.New()
	now := time.Now().UTC()

	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID: pid, FullName: "Relay Patient", Email: uuid.New().String() + "@clinic.example",
		Phone: "+33655556666", DateOfBirth: "1987-07-07", RegisteredAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CheckInPatientV1{
		EntryID: eid, PatientID: pid, QueueNumber: "R01", TriageReason: "Migraine", Priority: "urgent", CheckedInAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CallPatientV1{EntryID: eid, Room: "Room 4", CalledAt: now}); err != nil {
		t.Fatal(err)
	}

	// 1. Real reception OutboundRelay -> real consultation PatientCalled Inbound ACL.
	var calledPE store.PersistedEvent
	if err := testPool.QueryRow(ctx, `SELECT global_position, event_id, stream_type, stream_id, stream_version, event_type, event_version, payload FROM reception.events WHERE stream_id = $1 AND event_type = 'PatientCalled'`, eid.String()).Scan(
		&calledPE.GlobalPosition, &calledPE.EventID, &calledPE.StreamType, &calledPE.StreamID, &calledPE.StreamVersion, &calledPE.EventType, &calledPE.EventVersion, &calledPE.Payload,
	); err != nil {
		t.Fatal(err)
	}
	recRelay := receptionReactors.NewOutboundRelay(testPool, env.recCrypto, env.recFC, env.transitEnv, pub)
	if err := recRelay.React(ctx, calledPE); err != nil {
		t.Fatalf("reception OutboundRelay PatientCalled: %v", err)
	}
	calledMsgs := pub.msgs[receptionEvents.TopicPatientCalledV1]
	if len(calledMsgs) != 1 {
		t.Fatalf("expected 1 PatientCalled message, got %d", len(calledMsgs))
	}
	if err := consultationSubs.NewPatientCalledHandler(env.cmdBus, env.transitEnv)(calledMsgs[0]); err != nil {
		t.Fatalf("consultation PatientCalled Inbound ACL: %v", err)
	}
	cons, err := query.Execute[[]consultationQueries.ConsultationDTO](ctx, env.queryBus, consultationQueries.ListConsultationsV1{EntryID: &eid})
	if err != nil || len(cons) != 1 || cons[0].TriageReason != "Migraine" {
		t.Fatalf("expected opened consultation with Migraine, got cons=%+v err=%v", cons, err)
	}
	cid := cons[0].ConsultationID

	// 2. Real consultation OutboundRelay -> real reception ConsultationRecorded Inbound ACL.
	if err := env.cmdBus.Dispatch(ctx, consultationCmds.RecordConsultationV1{
		ConsultationID: cid, ClinicianID: "dr-relay", ClinicalNotes: "Rest advised", DiagnosisSummary: "Tension headache", RecordedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	var recPE store.PersistedEvent
	if err := testPool.QueryRow(ctx, `SELECT global_position, event_id, stream_type, stream_id, stream_version, event_type, event_version, payload FROM consultation.events WHERE stream_id = $1 AND event_type = 'ConsultationRecorded'`, cid.String()).Scan(
		&recPE.GlobalPosition, &recPE.EventID, &recPE.StreamType, &recPE.StreamID, &recPE.StreamVersion, &recPE.EventType, &recPE.EventVersion, &recPE.Payload,
	); err != nil {
		t.Fatal(err)
	}
	conFC, _ := consultationPersist.NewFieldCodec()
	conCrypto := &consultationPersist.CryptoDeps{Env: env.conEnv, KeyStore: env.conKeyStore}
	conRelay := consultationReactors.NewOutboundRelay(testPool, conCrypto, conFC, pub)
	if err := conRelay.React(ctx, recPE); err != nil {
		t.Fatalf("consultation OutboundRelay ConsultationRecorded: %v", err)
	}
	if err := receptionSubs.NewConsultationRecordedHandler(env.cmdBus)(pub.msgs[consultationEvents.TopicConsultationRecordedV1][0]); err != nil {
		t.Fatalf("reception ConsultationRecorded Inbound ACL: %v", err)
	}
	entry, err := query.Execute[receptionQueries.QueueEntryDTO](ctx, env.queryBus, receptionQueries.GetQueueEntryV1{EntryID: eid})
	if err != nil || entry.Status != "completed" {
		t.Fatalf("expected queue entry completed, got %+v err=%v", entry, err)
	}

	// 3. Real reception OutboundRelay -> real consultation PatientErased Inbound ACL.
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{PatientID: pid, Reason: "gdpr_relay", ErasedAt: now}); err != nil {
		t.Fatal(err)
	}
	var erasedPE store.PersistedEvent
	if err := testPool.QueryRow(ctx, `SELECT global_position, event_id, stream_type, stream_id, stream_version, event_type, event_version, payload FROM reception.events WHERE stream_id = $1 AND event_type = 'PatientErased'`, pid.String()).Scan(
		&erasedPE.GlobalPosition, &erasedPE.EventID, &erasedPE.StreamType, &erasedPE.StreamID, &erasedPE.StreamVersion, &erasedPE.EventType, &erasedPE.EventVersion, &erasedPE.Payload,
	); err != nil {
		t.Fatal(err)
	}
	if err := recRelay.React(ctx, erasedPE); err != nil {
		t.Fatalf("reception OutboundRelay PatientErased: %v", err)
	}
	finder := func(ctx context.Context, patientID uuid.UUID) ([]uuid.UUID, error) {
		rows, err := testPool.Query(ctx, `SELECT consultation_id FROM consultation.consultation_records WHERE patient_id = $1 AND status <> 'erased'`, patientID.String())
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []uuid.UUID
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return nil, err
			}
			out = append(out, uuid.MustParse(s))
		}
		return out, rows.Err()
	}
	if err := consultationSubs.NewPatientErasedHandler(env.cmdBus, finder)(pub.msgs[receptionEvents.TopicPatientErasedV1][0]); err != nil {
		t.Fatalf("consultation PatientErased Inbound ACL: %v", err)
	}
	conAfter, err := query.Execute[consultationQueries.ConsultationDTO](ctx, env.queryBus, consultationQueries.GetConsultationV1{ConsultationID: cid})
	if err != nil || conAfter.Status != "erased" || conAfter.ClinicalNotes != "" {
		t.Fatalf("expected erased consultation after real relay+ACL, got %+v err=%v", conAfter, err)
	}
}

func TestLoadSnapshotDecryptsKioskCredential(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)
	kid := uuid.New()
	now := time.Now().UTC()
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.IssueKioskCredentialV1{
		CredentialID: kid, KioskLabel: "SnapLobby", SecretMaterial: "snap-v1", IssuedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 5; i++ {
		if err := env.cmdBus.Dispatch(ctx, receptionCmds.RotateKioskCredentialV1{
			CredentialID: kid, SecretMaterial: "snap-v" + string(rune('0'+i)), RotatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	recSnap, err := snappostgres.NewStore(&snappostgres.StoreConfig{SnapshotsTable: receptionPersist.SnapshotsTable})
	if err != nil {
		t.Fatal(err)
	}
	err = cqrspostgres.InReadTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		st, ver, found, err := receptionPersist.LoadSnapshot[receptionDomain.KioskCredentialState](
			ctx, env.recCrypto, recSnap, tx, receptionPersist.StreamTypeKioskCredential, kid.String(),
			receptionPersist.KeyScopeKioskCredential, kid.String(), false,
		)
		if err != nil {
			return err
		}
		if !found || ver != 5 || st.KioskLabel != "SnapLobby" || st.SecretMaterial != "snap-v5" {
			t.Fatalf("unexpected loaded snapshot: found=%v ver=%d state=%+v", found, ver, st)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("LoadSnapshot failed: %v", err)
	}
}
