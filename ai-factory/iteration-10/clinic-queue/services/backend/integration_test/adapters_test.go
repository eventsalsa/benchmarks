//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	consultationSubs "github.com/clinic-queue/backend/internal/component/consultation/infra/subscribers"
	consultationPub "github.com/clinic-queue/backend/internal/component/consultation/public"
	consultationCmds "github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	receptionV1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	receptionPub "github.com/clinic-queue/backend/internal/component/reception/public"
	receptionCmds "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
)

func TestPatientCalledInboundACLValidationAndRoundTrip(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)
	handler := consultationSubs.NewPatientCalledHandler(env.cmdBus, env.transitEnv)

	makeMsg := func(eventID, alg, triage string) *message.Message {
		aad, err := messaging.BuildAAD(eventID, receptionEvents.TopicPatientCalledV1, receptionEvents.BoundedContext)
		if err != nil {
			t.Fatal(err)
		}
		pt, _ := json.Marshal(&receptionEvents.PatientCalledSensitiveV1{TriageReason: triage})
		sealed, err := env.transitEnv.Seal(ctx, pt, aad)
		if err != nil {
			t.Fatal(err)
		}
		pb := &receptionEvents.PatientCalledV1{
			EventId:   eventID,
			EntryId:   uuid.New().String(),
			PatientId: uuid.New().String(),
			Room:      "Room 9",
			SensitiveData: &receptionEvents.SealedPayload{
				Algorithm:  alg,
				KekId:      sealed.KEKID,
				WrappedDek: sealed.WrappedDEK,
				Ciphertext: sealed.Ciphertext,
			},
			CalledAt: timestamppb.New(time.Now().UTC()),
		}
		payload, _ := proto.Marshal(pb)
		msg := message.NewMessage(eventID, payload)
		msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
		msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
		msg.Metadata.Set(messaging.MetaType, receptionEvents.TopicPatientCalledV1)
		msg.Metadata.Set(messaging.MetaBC, receptionEvents.BoundedContext)
		msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeProtobuf))
		msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
		msg.Metadata.Set(messaging.MetaEventID, eventID)
		return msg
	}

	// Disallowed algorithm rejected.
	if err := handler(makeMsg(uuid.New().String(), "aes-128-ecb", "secret")); err == nil {
		t.Fatal("expected error for disallowed algorithm")
	}

	// Mismatched event_id rejected.
	bad := makeMsg(uuid.New().String(), receptionEvents.AlgorithmAES256GCM, "secret")
	bad.Metadata.Set(messaging.MetaEventID, uuid.New().String())
	if err := handler(bad); err == nil {
		t.Fatal("expected error for event_id mismatch")
	}

	// Valid message opens consultation cleanly.
	if err := handler(makeMsg(uuid.New().String(), receptionEvents.AlgorithmAES256GCM, "Sore throat")); err != nil {
		t.Fatalf("expected valid PatientCalled message to succeed, got %v", err)
	}
}

func TestStreamReplayRedactsErasedFields(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	pid := uuid.New()
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID: pid, FullName: "Replay Name", Email: "replay@clinic.example",
		Phone: "+33611112222", DateOfBirth: "1985-04-04", RegisteredAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{
		PatientID: pid, Reason: "gdpr_replay", ErasedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	// Actually replay reception.events for the erased patient and verify erasable fields decode to "".
	var replayed []any
	if err := cqrspostgres.InReadTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		replayed, _, err = env.patientRepo.LoadTx(ctx, tx, pid.String())
		return err
	}); err != nil {
		t.Fatalf("replay erased patient stream: %v", err)
	}
	if len(replayed) != 2 {
		t.Fatalf("expected 2 replayed events (PatientRegistered, PatientErased), got %d", len(replayed))
	}
	reg, ok := replayed[0].(receptionV1.PatientRegistered)
	if !ok {
		t.Fatalf("expected PatientRegistered at index 0, got %T", replayed[0])
	}
	if reg.FullName != "" || reg.Email != "" || reg.Phone != "" || reg.DateOfBirth != "" {
		t.Fatalf("expected redacted empty erasable fields after key destruction, got %+v", reg)
	}
}

func TestConcurrentOpenConsultationAndDestroyPatientKey(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	for trial := 0; trial < 5; trial++ {
		pid := uuid.New()
		cid := uuid.New()
		eid := uuid.New()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			err := env.cmdBus.Dispatch(ctx, consultationCmds.OpenConsultationV1{
				ConsultationID: cid, EntryID: eid, PatientID: pid,
				Room: "Room R", TriageReason: "Race", OpenedAt: time.Now().UTC(),
			})
			if err != nil && !errors.Is(err, consultationPub.ErrPatientErased) {
				t.Errorf("unexpected open error: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := env.cmdBus.Dispatch(ctx, consultationCmds.DestroyPatientKeyV1{PatientID: pid}); err != nil {
				t.Errorf("unexpected destroy error: %v", err)
			}
		}()
		wg.Wait()

		var activeKeys int
		if err := testPool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, pid.String()).Scan(&activeKeys); err != nil {
			t.Fatal(err)
		}
		if activeKeys != 0 {
			t.Fatalf("trial %d: expected 0 active keys after concurrent destroy, got %d", trial, activeKeys)
		}
	}
}

func TestConcurrentCheckInAndErasePatient(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	for trial := 0; trial < 5; trial++ {
		pid := uuid.New()
		if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
			PatientID: pid, FullName: "Race Patient", Email: uuid.New().String() + "@clinic.example",
			Phone: "+33600000000", DateOfBirth: "1990-01-01", RegisteredAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			err := env.cmdBus.Dispatch(ctx, receptionCmds.CheckInPatientV1{
				EntryID: uuid.New(), PatientID: pid, QueueNumber: "R1",
				TriageReason: "Race", Priority: "normal", CheckedInAt: time.Now().UTC(),
			})
			if err != nil && !errors.Is(err, receptionPub.ErrPatientErased) && !errors.Is(err, encryption.ErrKeyNotFound) {
				t.Errorf("unexpected checkin error: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{
				PatientID: pid, Reason: "race", ErasedAt: time.Now().UTC(),
			}); err != nil {
				t.Errorf("unexpected erase error: %v", err)
			}
		}()
		wg.Wait()

		var activeKeys int
		if err := testPool.QueryRow(ctx, `SELECT count(*) FROM reception.encryption_keys WHERE scope = 'reception.patient' AND scope_id = $1`, pid.String()).Scan(&activeKeys); err != nil {
			t.Fatal(err)
		}
		if activeKeys != 0 {
			t.Fatalf("trial %d: expected 0 active keys after erase, got %d", trial, activeKeys)
		}
	}
}
