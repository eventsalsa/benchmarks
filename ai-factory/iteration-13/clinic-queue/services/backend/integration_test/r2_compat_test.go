//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	coneventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	coneventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	conpersistence "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	conpubv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
	conqueriesv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v2"
	receventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	receventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	recpersistence "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	reccommands "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	recpubv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
	recqueriesv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v2"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func TestRelease1ToRelease2BackwardCompatibility(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	// Register a real patient via R2 so keys & profiles exist for erasure testing at the end.
	recCtx := actorCtx("", auth.RoleReceptionist, "rec-compat")
	poCtx := actorCtx("", auth.RolePrivacyOfficer, "po-compat")
	pid := uuid.New().String()
	qid := "q-r1-" + uuid.New().String()[:8]
	eid := uuid.New().String()

	if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
		PatientId: pid, FullName: "Legacy R1 Patient", Email: uniqueEmail("r1"), Phone: "+1-555-0999", DateOfBirth: "1975-03-15", RegisteredAt: tsNow(),
	}); err != nil {
		t.Fatalf("register patient: %v", err)
	}
	waitForPatientProfile(t, pid)

	recStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(recpersistence.EventsTable),
		storepostgres.WithStreamHeadsTable(recpersistence.StreamHeadsTable),
	))
	conStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(conpersistence.EventsTable),
		storepostgres.WithStreamHeadsTable(conpersistence.StreamHeadsTable),
	))
	recSnapStore, err := snappostgres.NewStore(snappostgres.NewStoreConfig(snappostgres.WithSnapshotsTable(recpersistence.SnapshotsTable)))
	if err != nil {
		t.Fatalf("rec snap store: %v", err)
	}
	conSnapStore, err := snappostgres.NewStore(snappostgres.NewStoreConfig(snappostgres.WithSnapshotsTable(conpersistence.SnapshotsTable)))
	if err != nil {
		t.Fatalf("con snap store: %v", err)
	}
	conKS := encpostgres.NewStore(env.cryptoB.Envelope, encpostgres.Config{
		Schema: conpersistence.SchemaName,
		Table:  conpersistence.EncryptionKeysTable,
	})
	recCodec, err := recpersistence.NewEventCodec(env.cryptoB.Envelope, env.recKS)
	if err != nil {
		t.Fatalf("rec codec: %v", err)
	}
	conCodec, err := conpersistence.NewEventCodec(env.cryptoB.Envelope, conKS)
	if err != nil {
		t.Fatalf("con codec: %v", err)
	}

	mustJSON := func(v any) []byte {
		b, mErr := json.Marshal(v)
		if mErr != nil {
			t.Fatalf("marshal json: %v", mErr)
		}
		return b
	}

	// Seed genuine Release 1 v1 events + SchemaVersion=1 snapshots + R1 projection rows.
	err = pgx.BeginFunc(ctx, env.adminPool, func(tx pgx.Tx) error {
		recEvents := []store.Event{
			{
				EventID: uuid.New(), StreamType: recpersistence.StreamTypeClinicQueue, StreamID: qid,
				EventType: "QueueEntryCheckedIn", EventVersion: 1, CreatedAt: now,
				Payload: mustJSON(receventsv1.QueueEntryCheckedIn{
					QueueID: qid, EntryID: eid, PatientID: pid, TicketNumber: "A-001", Priority: "normal", CheckedInAt: now,
				}),
			},
			{
				EventID: uuid.New(), StreamType: recpersistence.StreamTypeClinicQueue, StreamID: qid,
				EventType: "QueueEntryCalled", EventVersion: 1, CreatedAt: now.Add(time.Second),
				Payload: mustJSON(receventsv1.QueueEntryCalled{
					QueueID: qid, EntryID: eid, PatientID: pid, TicketNumber: "A-001", RoomCode: "R-1", CalledAt: now.Add(time.Second),
				}),
			},
			{
				EventID: uuid.New(), StreamType: recpersistence.StreamTypeClinicQueue, StreamID: qid,
				EventType: "QueueEntryCompleted", EventVersion: 1, CreatedAt: now.Add(2 * time.Second),
				Payload: mustJSON(receventsv1.QueueEntryCompleted{
					QueueID: qid, EntryID: eid, PatientID: pid, TicketNumber: "A-001", CompletedAt: now.Add(2 * time.Second),
				}),
			},
		}
		if _, aErr := recStore.Append(ctx, tx, store.NoStream(), recEvents); aErr != nil {
			return aErr
		}
		r1QueueSnap, _ := json.Marshal(map[string]any{
			"id": qid, "next_seq": 1, "next_normal_seq": 1, "next_urgent_seq": 0,
			"entries": map[string]any{
				eid: map[string]any{
					"entry_id": eid, "patient_id": pid, "ticket_number": "A-001",
					"priority": "normal", "status": "completed", "room_code": "R-1", "seq": 1,
					"checked_in_at": now, "called_at": now.Add(time.Second), "closed_at": now.Add(2 * time.Second),
				},
			},
		})
		if pErr := recSnapStore.Put(ctx, tx, &snapshot.Snapshot{
			StreamType: recpersistence.StreamTypeClinicQueue, StreamID: qid,
			StreamVersion: 3, SchemaVersion: 1, Payload: r1QueueSnap,
		}); pErr != nil {
			return pErr
		}
		if _, eErr := tx.Exec(ctx, `
			INSERT INTO reception.queue_board (
				entry_id, queue_id, patient_id, ticket_number, priority, status, room_code, checked_in_at, called_at, closed_at, stream_version
			) VALUES ($1, $2, $3, 'A-001', 'normal', 'completed', 'R-1', $4, $5, $6, 3)
		`, eid, qid, pid, now, now.Add(time.Second), now.Add(2*time.Second)); eErr != nil {
			return eErr
		}

		conEvents := []store.Event{
			{
				EventID: uuid.New(), StreamType: conpersistence.StreamTypeConsultation, StreamID: eid,
				EventType: "ConsultationOpened", EventVersion: 1, CreatedAt: now.Add(time.Second),
				Payload: mustJSON(coneventsv1.ConsultationOpened{
					ConsultationID: eid, QueueID: qid, EntryID: eid, PatientID: pid, TicketNumber: "A-001", RoomCode: "R-1", OpenedAt: now.Add(time.Second),
				}),
			},
			{
				EventID: uuid.New(), StreamType: conpersistence.StreamTypeConsultation, StreamID: eid,
				EventType: "ConsultationStarted", EventVersion: 1, CreatedAt: now.Add(2 * time.Second),
				Payload: mustJSON(coneventsv1.ConsultationStarted{
					ConsultationID: eid, PatientID: pid, ClinicianID: "legacy-doc", StartedAt: now.Add(2 * time.Second),
				}),
			},
			{
				EventID: uuid.New(), StreamType: conpersistence.StreamTypeConsultation, StreamID: eid,
				EventType: "ConsultationCompleted", EventVersion: 1, CreatedAt: now.Add(3 * time.Second),
				Payload: mustJSON(coneventsv1.ConsultationCompleted{
					ConsultationID: eid, QueueID: qid, EntryID: eid, PatientID: pid, OutcomeCode: "completed", CompletedAt: now.Add(3 * time.Second),
				}),
			},
		}
		if _, aErr := conStore.Append(ctx, tx, store.NoStream(), conEvents); aErr != nil {
			return aErr
		}
		r1ConSnap, _ := json.Marshal(map[string]any{
			"id": eid, "exists": true, "queue_id": qid, "entry_id": eid, "patient_id": pid,
			"ticket_number": "A-001", "room_code": "R-1", "clinician_id": "legacy-doc",
			"status": "completed", "outcome_code": "completed",
			"opened_at": now.Add(time.Second), "started_at": now.Add(2 * time.Second), "completed_at": now.Add(3 * time.Second),
		})
		if pErr := conSnapStore.Put(ctx, tx, &snapshot.Snapshot{
			StreamType: conpersistence.StreamTypeConsultation, StreamID: eid,
			StreamVersion: 3, SchemaVersion: 1, Payload: r1ConSnap,
		}); pErr != nil {
			return pErr
		}
		if _, eErr := tx.Exec(ctx, `
			INSERT INTO consultations.consultation_summaries (
				consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code, clinician_id,
				status, outcome_code, patient_erased, opened_at, started_at, completed_at, stream_version
			) VALUES ($1, $2, $3, $4, 'A-001', 'R-1', 'legacy-doc', 'completed', 'completed', FALSE, $5, $6, $7, 3)
		`, eid, qid, eid, pid, now.Add(time.Second), now.Add(2*time.Second), now.Add(3*time.Second)); eErr != nil {
			return eErr
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed R1 data: %v", err)
	}

	// Verify v1->v2 upcasting NEVER fabricates priority/triage_priority or referral metadata!
	err = pgx.BeginFunc(ctx, env.adminPool, func(tx pgx.Tx) error {
		recStream, rErr := recStore.ReadStream(ctx, tx, recpersistence.StreamTypeClinicQueue, qid, nil, nil)
		if rErr != nil {
			return rErr
		}
		decodedRec, dErr := recCodec.Decode(ctx, tx, recStream.Events)
		if dErr != nil {
			return dErr
		}
		calledV2, ok := decodedRec[1].(receventsv2.QueueEntryCalled)
		if !ok || calledV2.Priority != nil {
			t.Fatalf("expected QueueEntryCalled v1->v2 with nil Priority, got %#v", decodedRec[1])
		}
		compV2, ok := decodedRec[2].(receventsv2.QueueEntryCompleted)
		if !ok || compV2.ReferralRequested || compV2.ReferralSpecialty != nil {
			t.Fatalf("expected QueueEntryCompleted v1->v2 with ReferralRequested=false/nil specialty, got %#v", decodedRec[2])
		}

		// Snapshot SchemaVersion=1 loads seamlessly when requesting maxSchemaVersion=2.
		qSnap, sErr := recSnapStore.Get(ctx, tx, recpersistence.StreamTypeClinicQueue, qid, recpersistence.SnapshotSchemaVersion)
		if sErr != nil || qSnap.SchemaVersion != 1 {
			t.Fatalf("expected R1 queue snapshot loaded, got err=%v ver=%d", sErr, qSnap.SchemaVersion)
		}
		if _, dErr := recpersistence.NewClinicQueueSnapshotCodec().Decode(ctx, tx, snapshot.PayloadMeta{
			StreamType: recpersistence.StreamTypeClinicQueue, StreamID: qid, StreamVersion: qSnap.StreamVersion, SchemaVersion: qSnap.SchemaVersion,
		}, qSnap.Payload); dErr != nil {
			t.Fatalf("decode R1 queue snapshot: %v", dErr)
		}

		conStream, rErr := conStore.ReadStream(ctx, tx, conpersistence.StreamTypeConsultation, eid, nil, nil)
		if rErr != nil {
			return rErr
		}
		decodedCon, dErr := conCodec.Decode(ctx, tx, conStream.Events)
		if dErr != nil {
			return dErr
		}
		openedV2, ok := decodedCon[0].(coneventsv2.ConsultationOpened)
		if !ok || openedV2.TriagePriority != nil {
			t.Fatalf("expected ConsultationOpened v1->v2 with nil TriagePriority, got %#v", decodedCon[0])
		}
		cCompV2, ok := decodedCon[2].(coneventsv2.ConsultationCompleted)
		if !ok || cCompV2.ReferralSpecialty != nil || cCompV2.ReferralNotes != nil {
			t.Fatalf("expected ConsultationCompleted v1->v2 with nil referral fields, got %#v", decodedCon[2])
		}

		cSnap, sErr := conSnapStore.Get(ctx, tx, conpersistence.StreamTypeConsultation, eid, conpersistence.SnapshotSchemaVersion)
		if sErr != nil || cSnap.SchemaVersion != 1 {
			t.Fatalf("expected R1 consultation snapshot loaded, got err=%v ver=%d", sErr, cSnap.SchemaVersion)
		}
		if _, dErr := conpersistence.NewConsultationSnapshotCodec(env.cryptoB.Envelope, conKS).Decode(ctx, tx, snapshot.PayloadMeta{
			StreamType: conpersistence.StreamTypeConsultation, StreamID: eid, StreamVersion: cSnap.StreamVersion, SchemaVersion: cSnap.SchemaVersion,
		}, cSnap.Payload); dErr != nil {
			t.Fatalf("decode R1 consultation snapshot: %v", dErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verify R1 upcast/snapshots: %v", err)
	}

	// Verify V2 display queries on R1 rows leave nullable R2 fields unset/false.
	qe, err := query.Execute[*recqueriesv2.QueueEntryView](ctx, env.queryBus, &recqueriesv2.GetQueueEntry{QueueId: qid, EntryId: eid})
	if err != nil || qe.GetReferralRequested() || qe.ReferralSpecialty != nil || qe.EscalationReason != nil {
		t.Fatalf("unexpected R1 queue entry view: err=%v v=%+v", err, qe)
	}
	cv, err := query.Execute[*conqueriesv2.ConsultationView](ctx, env.queryBus, &conqueriesv2.GetConsultation{ConsultationId: eid})
	if err != nil || cv.TriagePriority != nil || cv.ReferralSpecialty != nil || cv.ReferralNotes != nil {
		t.Fatalf("unexpected R1 consultation view: err=%v v=%+v", err, cv)
	}

	// GDPR erasure on the legacy R1 patient succeeds seamlessly.
	if err := env.cmdBus.Dispatch(poCtx, &reccommands.ErasePatient{
		PatientId: pid, Reason: "gdpr_r1_compat", ErasedAt: tsNow(),
	}); err != nil {
		t.Fatalf("erase R1 patient: %v", err)
	}
	waitForPatientErasedInConsultations(t, pid)
}

func TestInboundV1BrokerContractBackwardCompatibility(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()

	recCtx := actorCtx("", auth.RoleReceptionist, "rec-v1msg")
	pid := uuid.New().String()
	qid := "q-v1msg-" + uuid.New().String()[:8]
	eid := uuid.New().String()

	// Create patient and real called queue entry in reception so .v1 ConsultationCompleted can transition it.
	if err := env.cmdBus.Dispatch(recCtx, &reccommands.RegisterPatient{
		PatientId: pid, FullName: "V1 Broker Patient", Email: uniqueEmail("v1msg"), Phone: "+1-555-0888", DateOfBirth: "1980-10-10", RegisteredAt: tsNow(),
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
		QueueId: qid, RoomCode: "R-V1", CalledAt: tsNow(),
	}); err != nil {
		t.Fatalf("call-next: %v", err)
	}
	waitForQueueEntryStatus(t, qid, eid, "called")

	// 1. Publish raw .v1 QueueEntryCalled message for a fresh entry_id -> consultations opens with triage_priority=NULL!
	v1EntryID := uuid.New().String()
	calledEvID := uuid.New().String()
	calledBytes, err := proto.Marshal(&recpubv1.QueueEntryCalled{
		EventId: calledEvID, QueueId: qid, EntryId: v1EntryID, PatientId: pid,
		TicketNumber: "A-999", RoomCode: "R-LEGACY", CalledAt: timestamppb.New(now),
	})
	if err != nil {
		t.Fatalf("marshal v1 QueueEntryCalled: %v", err)
	}
	calledMsg := message.NewMessage(calledEvID, calledBytes)
	if err := (messaging.Envelope{
		Kind: messaging.KindEvent, Scope: messaging.ScopeContract,
		Type: recpublic.EventTypeQueueEntryCalled, BC: recpublic.BoundedContext,
		ContentType: messaging.ContentTypeProtobuf, TraceID: calledEvID,
		CausationID: calledEvID, EventID: calledEvID, Encryption: messaging.EncryptionNone,
	}).ApplyToMap(calledMsg.Metadata); err != nil {
		t.Fatalf("headers: %v", err)
	}
	if err := env.rawPub.Publish(recpublic.TopicQueueEntryCalled, calledMsg); err != nil {
		t.Fatalf("publish v1 QueueEntryCalled: %v", err)
	}
	waitForConsultationStatus(t, v1EntryID, "pending")
	cv, err := query.Execute[*conqueriesv2.ConsultationView](ctx, env.queryBus, &conqueriesv2.GetConsultation{ConsultationId: v1EntryID})
	if err != nil || cv.TriagePriority != nil {
		t.Fatalf("expected .v1 QueueEntryCalled to leave triage_priority NULL/nil, got err=%v v=%+v", err, cv)
	}

	// 2. Publish raw .v1 ConsultationCompleted message -> reception marks entry completed with referral_requested=false!
	compEvID := uuid.New().String()
	compBytes, err := proto.Marshal(&conpubv1.ConsultationCompleted{
		EventId: compEvID, ConsultationId: eid, QueueId: qid, EntryId: eid,
		PatientId: pid, OutcomeCode: "completed", CompletedAt: timestamppb.New(now),
	})
	if err != nil {
		t.Fatalf("marshal v1 ConsultationCompleted: %v", err)
	}
	compMsg := message.NewMessage(compEvID, compBytes)
	if err := (messaging.Envelope{
		Kind: messaging.KindEvent, Scope: messaging.ScopeContract,
		Type: conpublic.EventTypeConsultationCompleted, BC: conpublic.BoundedContext,
		ContentType: messaging.ContentTypeProtobuf, TraceID: compEvID,
		CausationID: compEvID, EventID: compEvID, Encryption: messaging.EncryptionNone,
	}).ApplyToMap(compMsg.Metadata); err != nil {
		t.Fatalf("headers: %v", err)
	}
	if err := env.rawPub.Publish(conpublic.TopicConsultationCompleted, compMsg); err != nil {
		t.Fatalf("publish v1 ConsultationCompleted: %v", err)
	}
	waitForQueueEntryStatus(t, qid, eid, "completed")
	qe, err := query.Execute[*recqueriesv2.QueueEntryView](ctx, env.queryBus, &recqueriesv2.GetQueueEntry{QueueId: qid, EntryId: eid})
	if err != nil || qe.GetReferralRequested() || qe.ReferralSpecialty != nil {
		t.Fatalf("expected .v1 ConsultationCompleted to set referral_requested=false/nil specialty, got err=%v v=%+v", err, qe)
	}
}
