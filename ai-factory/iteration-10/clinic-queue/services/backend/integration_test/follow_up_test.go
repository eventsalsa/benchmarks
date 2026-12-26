//go:build integration

package integration_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"

	receptionV1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	receptionV2 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v2"
	receptionPersist "github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	receptionPub "github.com/clinic-queue/backend/internal/component/reception/public"
	receptionCmds "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
)

func TestFollowUpLifecycleErasureAndNoRecreation(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	pid := uuid.New()
	fid := uuid.New()
	schedAt := time.Date(2027, 2, 1, 9, 30, 0, 0, time.UTC)
	secretReason := "Confidential oncology follow-up"

	// Unknown patient rejected.
	err := env.cmdBus.Dispatch(ctx, receptionCmds.ScheduleFollowUpV1{
		FollowUpID: uuid.New(), PatientID: uuid.New(), ScheduledFor: schedAt, Reason: secretReason, CreatedAt: time.Now().UTC(),
	})
	if !errors.Is(err, receptionPub.ErrPatientNotFound) {
		t.Fatalf("expected ErrPatientNotFound, got %v", err)
	}

	// Register patient and schedule follow-up.
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID: pid, FullName: "FollowUp Patient", Email: uuid.New().String() + "@clinic.example",
		Phone: "+33622223333", DateOfBirth: "1988-08-08", RegisteredAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ScheduleFollowUpV1{
		FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: secretReason, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("schedule follow-up: %v", err)
	}

	// Plaintext reason must NOT appear in reception.events.
	var payload string
	if err := testPool.QueryRow(ctx, `SELECT payload::text FROM reception.events WHERE stream_id = $1 LIMIT 1`, fid.String()).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(payload, secretReason) {
		t.Fatalf("plaintext follow-up reason leaked into event payload: %s", payload)
	}

	// Read back decrypted follow-up.
	dto, err := query.Execute[receptionQueries.FollowUpDTO](ctx, env.queryBus, receptionQueries.GetFollowUpV1{FollowUpID: fid})
	if err != nil {
		t.Fatal(err)
	}
	if dto.Reason != secretReason || dto.Status != "scheduled" {
		t.Fatalf("unexpected follow-up dto: %+v", dto)
	}

	// Cancel follow-up.
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CancelFollowUpV1{
		FollowUpID: fid, Reason: "patient requested", CancelledAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	dto, err = query.Execute[receptionQueries.FollowUpDTO](ctx, env.queryBus, receptionQueries.GetFollowUpV1{FollowUpID: fid})
	if err != nil {
		t.Fatal(err)
	}
	if dto.Status != "cancelled" {
		t.Fatalf("expected cancelled status, got %s", dto.Status)
	}

	// Erase patient and verify follow-up reason is unreadable on both read and stream replay.
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{
		PatientID: pid, Reason: "gdpr_fu", ErasedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	dto, err = query.Execute[receptionQueries.FollowUpDTO](ctx, env.queryBus, receptionQueries.GetFollowUpV1{FollowUpID: fid})
	if err != nil {
		t.Fatalf("read follow-up after erasure failed: %v", err)
	}
	if dto.Reason != "" {
		t.Fatalf("expected redacted empty follow-up reason after erasure, got %q", dto.Reason)
	}

	var replayed []any
	if err := cqrspostgres.InReadTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		replayed, _, err = env.followUpRepo.LoadTx(ctx, tx, fid.String())
		return err
	}); err != nil {
		t.Fatalf("replay follow-up stream after erasure: %v", err)
	}
	fuEv, ok := replayed[0].(receptionV1.FollowUpScheduled)
	if !ok {
		t.Fatalf("expected FollowUpScheduled, got %T", replayed[0])
	}
	if fuEv.Reason != "" {
		t.Fatalf("expected redacted empty reason in stream replay, got %q", fuEv.Reason)
	}

	// Scheduling follow-up for erased patient must fail and never recreate DEKs.
	err = env.cmdBus.Dispatch(ctx, receptionCmds.ScheduleFollowUpV1{
		FollowUpID: uuid.New(), PatientID: pid, ScheduledFor: schedAt, Reason: "after erasure", CreatedAt: time.Now().UTC(),
	})
	if !errors.Is(err, receptionPub.ErrPatientErased) {
		t.Fatalf("expected ErrPatientErased, got %v", err)
	}
	var activeKeys int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM reception.encryption_keys WHERE scope = 'reception.patient' AND scope_id = $1`, pid.String()).Scan(&activeKeys); err != nil {
		t.Fatal(err)
	}
	if activeKeys != 0 {
		t.Fatalf("expected 0 active keys after rejected post-erasure follow-up, got %d", activeKeys)
	}
}

func TestPatientCalledV1UpcastsToV2WithDefaultNormalPriority(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	pid := uuid.New()
	eid := uuid.New()
	now := time.Now().UTC()

	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID: pid, FullName: "Legacy Patient", Email: uuid.New().String() + "@clinic.example",
		Phone: "+33644445555", DateOfBirth: "1980-01-01", RegisteredAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CheckInPatientV1{
		EntryID: eid, PatientID: pid, QueueNumber: "L01", TriageReason: "Legacy triage", Priority: "urgent", CheckedInAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	// Persist a historical frozen PatientCalled v1 event directly to reception.events.
	recStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable: receptionPersist.EventsTable, StreamHeadsTable: receptionPersist.StreamHeadsTable,
	})
	if err := cqrspostgres.InTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		sc := env.recCrypto.NewSessionCache(tx)
		defer sc.Close()
		se, err := env.recFC.Encode(ctx, sc, receptionPersist.StreamTypeQueueEntry, eid.String(), receptionV1.PatientCalled{
			EntryID: eid, PatientID: pid, Room: "Legacy Room", TriageReason: "Legacy triage", CalledAt: now,
		})
		if err != nil {
			return err
		}
		_, err = recStore.Append(ctx, tx, store.Exact(1), []store.Event{se})
		return err
	}); err != nil {
		t.Fatalf("append historical v1 PatientCalled: %v", err)
	}

	// Replay stream via queueRepo: encrypted v1 decrypts BEFORE upcasting to v2 with default Priority="normal".
	var replayed []any
	if err := cqrspostgres.InReadTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		replayed, _, err = env.queueRepo.LoadTx(ctx, tx, eid.String())
		return err
	}); err != nil {
		t.Fatalf("replay stream with historical v1 PatientCalled: %v", err)
	}
	if len(replayed) != 2 {
		t.Fatalf("expected 2 events, got %d", len(replayed))
	}
	v2Ev, ok := replayed[1].(receptionV2.PatientCalled)
	if !ok {
		t.Fatalf("expected upcasted v2.PatientCalled, got %T", replayed[1])
	}
	if v2Ev.Priority != "normal" || v2Ev.TriageReason != "Legacy triage" || v2Ev.Room != "Legacy Room" {
		t.Fatalf("unexpected upcasted v2.PatientCalled: %+v", v2Ev)
	}

	// Erase patient and verify post-erasure replay of historical v1 -> v2 decodes TriageReason to "".
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{
		PatientID: pid, Reason: "gdpr_v1_replay", ErasedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	var erasedReplayed []any
	if err := cqrspostgres.InReadTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		erasedReplayed, _, err = env.queueRepo.LoadTx(ctx, tx, eid.String())
		return err
	}); err != nil {
		t.Fatalf("post-erasure replay of v1 PatientCalled failed: %v", err)
	}
	erasedV2, ok := erasedReplayed[1].(receptionV2.PatientCalled)
	if !ok {
		t.Fatalf("expected upcasted v2.PatientCalled after erasure, got %T", erasedReplayed[1])
	}
	if erasedV2.Priority != "normal" || erasedV2.TriageReason != "" {
		t.Fatalf("expected Priority=normal and redacted TriageReason='', got %+v", erasedV2)
	}
}

func TestFollowUpDuplicateCancelAndConcurrentErase(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	pid := uuid.New()
	fid := uuid.New()
	schedAt := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)

	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID: pid, FullName: "Edge FU", Email: uuid.New().String() + "@clinic.example",
		Phone: "+33699990000", DateOfBirth: "1992-02-02", RegisteredAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ScheduleFollowUpV1{
		FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: "Initial", CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ScheduleFollowUpV1{
		FollowUpID: fid, PatientID: pid, ScheduledFor: schedAt, Reason: "Duplicate", CreatedAt: time.Now().UTC(),
	}); !errors.Is(err, receptionPub.ErrFollowUpExists) {
		t.Fatalf("expected ErrFollowUpExists, got %v", err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CancelFollowUpV1{
		FollowUpID: uuid.New(), Reason: "missing", CancelledAt: time.Now().UTC(),
	}); !errors.Is(err, receptionPub.ErrFollowUpNotFound) {
		t.Fatalf("expected ErrFollowUpNotFound, got %v", err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CancelFollowUpV1{
		FollowUpID: fid, Reason: "ok", CancelledAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.CancelFollowUpV1{
		FollowUpID: fid, Reason: "again", CancelledAt: time.Now().UTC(),
	}); !errors.Is(err, receptionPub.ErrInvalidStateTransition) {
		t.Fatalf("expected ErrInvalidStateTransition on double cancel, got %v", err)
	}

	// Concurrent ScheduleFollowUp vs ErasePatient must leave 0 active DEKs.
	for trial := 0; trial < 5; trial++ {
		rpid := uuid.New()
		if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
			PatientID: rpid, FullName: "Race FU", Email: uuid.New().String() + "@clinic.example",
			Phone: "+33600000001", DateOfBirth: "1990-01-01", RegisteredAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			err := env.cmdBus.Dispatch(ctx, receptionCmds.ScheduleFollowUpV1{
				FollowUpID: uuid.New(), PatientID: rpid, ScheduledFor: schedAt, Reason: "Race", CreatedAt: time.Now().UTC(),
			})
			if err != nil && !errors.Is(err, receptionPub.ErrPatientErased) {
				t.Errorf("unexpected schedule error: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{
				PatientID: rpid, Reason: "race", ErasedAt: time.Now().UTC(),
			}); err != nil {
				t.Errorf("unexpected erase error: %v", err)
			}
		}()
		wg.Wait()
		var activeKeys int
		if err := testPool.QueryRow(ctx, `SELECT count(*) FROM reception.encryption_keys WHERE scope = 'reception.patient' AND scope_id = $1`, rpid.String()).Scan(&activeKeys); err != nil {
			t.Fatal(err)
		}
		if activeKeys != 0 {
			t.Fatalf("trial %d: expected 0 active keys, got %d", trial, activeKeys)
		}
	}
}
