//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/clinic-queue/backend/internal/bootstrap"
	consultationCQRS "github.com/clinic-queue/backend/internal/component/consultation/infra/cqrs"
	consultationPersist "github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
	consultationProj "github.com/clinic-queue/backend/internal/component/consultation/infra/projections"
	consultationPub "github.com/clinic-queue/backend/internal/component/consultation/public"
	consultationCmds "github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	consultationQueries "github.com/clinic-queue/backend/internal/component/consultation/public/queries"
	receptionCQRS "github.com/clinic-queue/backend/internal/component/reception/infra/cqrs"
	receptionPersist "github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	receptionProj "github.com/clinic-queue/backend/internal/component/reception/infra/projections"
	receptionPub "github.com/clinic-queue/backend/internal/component/reception/public"
	receptionCmds "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
	"github.com/clinic-queue/backend/migrations"
)

var (
	testDSN  string
	testPool *pgxpool.Pool
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pgC, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("clinic"),
		tcpostgres.WithUsername("clinic"),
		tcpostgres.WithPassword("clinic"),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = pgC.Terminate(ctx) }()

	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "connection string: %v\n", err)
		os.Exit(1)
	}
	testDSN = dsn

	for i := 0; i < 30; i++ {
		if err := migrations.Apply(ctx, dsn); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse pool cfg: %v\n", err)
		os.Exit(1)
	}
	poolCfg.MaxConns = 12
	poolCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect pool: %v\n", err)
		os.Exit(1)
	}
	testPool = pool
	defer pool.Close()

	os.Exit(m.Run())
}

type testEnv struct {
	cmdBus       *command.Bus
	queryBus     *query.Bus
	transitEnv   *envelope.Envelope
	conEnv       *envelope.Envelope
	conKeyStore  *encpostgres.Store
	patientRepo  *cqrspostgres.EventRepository[any]
	followUpRepo *cqrspostgres.EventRepository[any]
	queueRepo    *cqrspostgres.EventRepository[any]
	recCrypto    *receptionPersist.CryptoDeps
	recFC        *receptionPersist.Codec[*receptionPersist.SessionCache]
}

func setupEnv(t *testing.T) testEnv {
	t.Helper()
	newEnv := func(id string) (*envelope.Envelope, *kek.CachingKeyring) {
		raw, err := bootstrap.DecodeKey32(id, bootstrap.GenerateDevKeyB64())
		if err != nil {
			t.Fatal(err)
		}
		kr, err := local.NewKeyringFromMap(map[string][]byte{id: raw}, id)
		if err != nil {
			t.Fatal(err)
		}
		ckr, err := kek.NewCachingKeyring(kr, kek.CacheConfig{TTL: 2 * time.Second, MaxEntries: 128})
		if err != nil {
			t.Fatal(err)
		}
		return envelope.New(ckr, aesgcm.New()), ckr
	}

	recEnv, recCKR := newEnv("reception-v1")
	conEnv, conCKR := newEnv("consultation-v1")
	transitEnv, _ := newEnv("transit-v1")

	hmacRaw, err := bootstrap.DecodeKey32("hmac", bootstrap.GenerateDevKeyB64())
	if err != nil {
		t.Fatal(err)
	}
	hasher, err := hash.NewHMACHasher(hmacRaw)
	if err != nil {
		t.Fatal(err)
	}

	recCrypto := &receptionPersist.CryptoDeps{
		Env:      recEnv,
		KeyStore: encpostgres.NewStore(recEnv, encpostgres.Config{Schema: receptionPersist.Schema, Table: receptionPersist.EncryptionKeysTable}),
		Hasher:   hasher,
	}
	conCrypto := &consultationPersist.CryptoDeps{
		Env:      conEnv,
		KeyStore: encpostgres.NewStore(conEnv, encpostgres.Config{Schema: consultationPersist.Schema, Table: consultationPersist.EncryptionKeysTable}),
	}
	recFC, err := receptionPersist.NewFieldCodec()
	if err != nil {
		t.Fatal(err)
	}
	conFC, err := consultationPersist.NewFieldCodec()
	if err != nil {
		t.Fatal(err)
	}

	recStore := storepostgres.NewStore(&storepostgres.StoreConfig{EventsTable: receptionPersist.EventsTable, StreamHeadsTable: receptionPersist.StreamHeadsTable})
	conStore := storepostgres.NewStore(&storepostgres.StoreConfig{EventsTable: consultationPersist.EventsTable, StreamHeadsTable: consultationPersist.StreamHeadsTable})
	recSnap, _ := snappostgres.NewStore(&snappostgres.StoreConfig{SnapshotsTable: receptionPersist.SnapshotsTable})
	conSnap, _ := snappostgres.NewStore(&snappostgres.StoreConfig{SnapshotsTable: consultationPersist.SnapshotsTable})

	recCodec := receptionPersist.NewBatchEventCodec(recCrypto, recFC)
	conCodec := consultationPersist.NewBatchEventCodec(conCrypto, conFC)

	patientRepo, _ := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB: testPool, EventStore: recStore, StreamType: receptionPersist.StreamTypePatient, Codec: recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.PatientDirectoryProjection(recCrypto, recFC)},
	})
	queueRepo, _ := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB: testPool, EventStore: recStore, StreamType: receptionPersist.StreamTypeQueueEntry, Codec: recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.QueueBoardProjection(recCrypto, recFC)},
	})
	kioskRepo, _ := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB: testPool, EventStore: recStore, StreamType: receptionPersist.StreamTypeKioskCredential, Codec: recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.KioskCredentialsProjection(recCrypto, recFC)},
	})
	followUpRepo, _ := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB: testPool, EventStore: recStore, StreamType: receptionPersist.StreamTypeFollowUp, Codec: recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.FollowUpsProjection(recCrypto, recFC)},
	})
	conRepo, _ := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB: testPool, EventStore: conStore, StreamType: consultationPersist.StreamTypeConsultation, Codec: conCodec,
		Projections: []cqrspostgres.Projection{consultationProj.ConsultationRecordsProjection(conCrypto, conFC)},
	})

	cmdObs, _ := command.ObservabilityMiddleware()
	isTransientOCC := func(err error) bool {
		return err != nil && (cqrspostgres.IsConcurrencyConflict(err) ||
			errors.Is(err, encryption.ErrKeyConflict) ||
			strings.Contains(err.Error(), "changed concurrently"))
	}
	cmdRetry, _ := command.RetryMiddleware(command.RetryConfig{MaxAttempts: 3, RetryIf: isTransientOCC})
	occExhausted := func(next command.UntypedFunc) command.UntypedFunc {
		return func(ctx context.Context, cmd any) error {
			err := next(ctx, cmd)
			if isTransientOCC(err) {
				return command.Reject(receptionPub.ErrInvalidStateTransition)
			}
			return err
		}
	}
	cmdBus, err := command.NewBus(
		command.WithErrorClassifier(func(err error) error {
			err = receptionCQRS.ClassifyError(err)
			if command.IsRejected(err) {
				return err
			}
			return consultationCQRS.ClassifyError(err)
		}),
		command.WithMiddleware(cmdObs, command.DisallowNestedCommandMiddleware(), occExhausted, cmdRetry),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := receptionCQRS.RegisterPatientCommands(cmdBus, receptionCQRS.HandlerDeps{
		Pool: testPool, PatientRepo: patientRepo, QueueEntryRepo: queueRepo, KioskCredRepo: kioskRepo, FollowUpRepo: followUpRepo,
		SnapshotStore: recSnap, Crypto: recCrypto, CachingKeyring: recCKR,
	}); err != nil {
		t.Fatal(err)
	}
	if err := consultationCQRS.RegisterConsultationCommands(cmdBus, consultationCQRS.HandlerDeps{
		Pool: testPool, ConsultationRepo: conRepo, SnapshotStore: conSnap,
		Crypto: conCrypto, CachingKeyring: conCKR,
	}); err != nil {
		t.Fatal(err)
	}

	qObs, _ := query.ObservabilityMiddleware()
	qBus, err := query.NewBus(query.WithMiddleware(qObs, query.DisallowInCommandMiddleware()))
	if err != nil {
		t.Fatal(err)
	}
	if err := receptionCQRS.RegisterPatientQueries(qBus, testPool, recCrypto); err != nil {
		t.Fatal(err)
	}
	if err := receptionCQRS.RegisterFollowUpQueries(qBus, testPool, recCrypto); err != nil {
		t.Fatal(err)
	}
	if err := consultationCQRS.RegisterConsultationQueries(qBus, testPool, conCrypto); err != nil {
		t.Fatal(err)
	}

	return testEnv{
		cmdBus: cmdBus, queryBus: qBus, transitEnv: transitEnv,
		conEnv: conEnv, conKeyStore: conCrypto.KeyStore,
		patientRepo: patientRepo, followUpRepo: followUpRepo, queueRepo: queueRepo,
		recCrypto: recCrypto, recFC: recFC,
	}
}

func TestEncryptionAtRestErasureAndEmailReuse(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	pid1 := uuid.New()
	pid2 := uuid.New()
	email := "gdpr.test@clinic.example"
	secretName := "Jane Sensitive Doe"

	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID:    pid1,
		FullName:     secretName,
		Email:        " " + strings.ToUpper(email) + " ",
		Phone:        "+33600000001",
		DateOfBirth:  "1991-05-12",
		RegisteredAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("register patient: %v", err)
	}

	// Duplicate email rejected.
	err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID:    uuid.New(),
		FullName:     "Duplicate",
		Email:        email,
		Phone:        "+33600000002",
		DateOfBirth:  "1992-01-01",
		RegisteredAt: time.Now().UTC(),
	})
	if !errors.Is(err, receptionPub.ErrDuplicateEmail) {
		t.Fatalf("expected ErrDuplicateEmail, got %v", err)
	}

	// Confirm plaintext PII is NOT stored in reception.events.
	var payload string
	if err := testPool.QueryRow(ctx, `SELECT payload::text FROM reception.events WHERE stream_id = $1 LIMIT 1`, pid1.String()).Scan(&payload); err != nil {
		t.Fatalf("read raw event payload: %v", err)
	}
	if strings.Contains(payload, secretName) || strings.Contains(payload, email) {
		t.Fatalf("plaintext PII leaked into event store payload: %s", payload)
	}

	// Read back decrypted patient via query.Bus.
	dto, err := query.Execute[receptionQueries.PatientDTO](ctx, env.queryBus, receptionQueries.GetPatientV1{PatientID: pid1})
	if err != nil {
		t.Fatalf("get patient: %v", err)
	}
	if dto.FullName != secretName || dto.Email != email {
		t.Fatalf("unexpected decrypted patient: %+v", dto)
	}

	// Erase patient 1.
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.ErasePatientV1{
		PatientID: pid1,
		Reason:    "patient_request",
		ErasedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("erase patient: %v", err)
	}

	// Verify directory scrubbed & email_bidx NULL.
	var erased bool
	var emailBidx *string
	if err := testPool.QueryRow(ctx, `SELECT erased, email_bidx FROM reception.patient_directory WHERE patient_id = $1`, pid1.String()).Scan(&erased, &emailBidx); err != nil {
		t.Fatalf("query scrubbed directory: %v", err)
	}
	if !erased || emailBidx != nil {
		t.Fatalf("expected erased=true and email_bidx=NULL, got erased=%v bidx=%v", erased, emailBidx)
	}

	// Original erased patient ID cannot be re-registered.
	err = env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID:    pid1,
		FullName:     "Resurrected",
		Email:        email,
		Phone:        "+33600000001",
		DateOfBirth:  "1991-05-12",
		RegisteredAt: time.Now().UTC(),
	})
	if !errors.Is(err, receptionPub.ErrPatientErased) {
		t.Fatalf("expected ErrPatientErased for erased ID, got %v", err)
	}

	// Same email CAN be registered under a new patient ID after erasure!
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RegisterPatientV1{
		PatientID:    pid2,
		FullName:     "Returning Patient",
		Email:        email,
		Phone:        "+33600000009",
		DateOfBirth:  "1991-05-12",
		RegisteredAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("expected email reuse under new patient ID to succeed, got %v", err)
	}
}

func TestKioskCredentialRotationAndRevocation(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	kid := uuid.New()
	if err := env.cmdBus.Dispatch(ctx, receptionCmds.IssueKioskCredentialV1{
		CredentialID:   kid,
		KioskLabel:     "Lobby-A",
		SecretMaterial: "kiosk-secret-v1",
		IssuedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("issue kiosk credential: %v", err)
	}

	ok, err := query.Execute[bool](ctx, env.queryBus, receptionQueries.VerifyKioskTokenV1{Secret: "kiosk-secret-v1"})
	if err != nil || !ok {
		t.Fatalf("expected v1 token active, got ok=%v err=%v", ok, err)
	}

	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RotateKioskCredentialV1{
		CredentialID:   kid,
		SecretMaterial: "kiosk-secret-v2",
		RotatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("rotate kiosk credential: %v", err)
	}

	oldOK, _ := query.Execute[bool](ctx, env.queryBus, receptionQueries.VerifyKioskTokenV1{Secret: "kiosk-secret-v1"})
	newOK, _ := query.Execute[bool](ctx, env.queryBus, receptionQueries.VerifyKioskTokenV1{Secret: "kiosk-secret-v2"})
	if oldOK || !newOK {
		t.Fatalf("expected old=false new=true after rotate, got old=%v new=%v", oldOK, newOK)
	}

	// Rotate 4 more times (total 6 events) to verify encrypted snapshot saved at version 5.
	for i := 3; i <= 6; i++ {
		if err := env.cmdBus.Dispatch(ctx, receptionCmds.RotateKioskCredentialV1{
			CredentialID:   kid,
			SecretMaterial: fmt.Sprintf("kiosk-secret-v%d", i),
			RotatedAt:      time.Now().UTC(),
		}); err != nil {
			t.Fatalf("rotate v%d: %v", i, err)
		}
	}
	var snapCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM reception.snapshots WHERE stream_type = 'KioskCredential' AND stream_id = $1 AND stream_version = 5`, kid.String()).Scan(&snapCount); err != nil {
		t.Fatalf("query snapshots: %v", err)
	}
	if snapCount != 1 {
		t.Fatalf("expected 1 snapshot at version 5, got %d", snapCount)
	}

	if err := env.cmdBus.Dispatch(ctx, receptionCmds.RevokeKioskCredentialV1{
		CredentialID: kid,
		Reason:       "decommissioned",
		RevokedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("revoke kiosk credential: %v", err)
	}

	afterRevoke, _ := query.Execute[bool](ctx, env.queryBus, receptionQueries.VerifyKioskTokenV1{Secret: "kiosk-secret-v6"})
	if afterRevoke {
		t.Fatalf("expected revoked token to fail verification")
	}
}

func TestPoisonTableJSONBPersistence(t *testing.T) {
	ctx := context.Background()
	for _, tbl := range []string{"reception.poison_messages", "consultation.poison_messages"} {
		_, err := testPool.Exec(ctx, `
			INSERT INTO `+tbl+` (source, message_id, event_type, reason, payload, metadata)
			VALUES ($1, $2, $3, $4, $5, $6::text::jsonb)
		`, "eventsalsa.poison.test", uuid.New().String(), "test.event", "disallowed algorithm", []byte("ciphertext"), `{"eventsalsa_bc":"reception"}`)
		if err != nil {
			t.Fatalf("insert into %s failed: %v", tbl, err)
		}
	}
}

func TestConsultationEncryptionErasureAndTransitSeal(t *testing.T) {
	ctx := context.Background()
	env := setupEnv(t)

	pid := uuid.New()
	eid := uuid.New()
	cid := uuid.New()
	eventID := uuid.New().String()

	// Verify stateless transit Seal/Open with topic-independent AAD.
	aad, err := messaging.BuildAAD(eventID, receptionEvents.TopicPatientCalledV1, receptionEvents.BoundedContext)
	if err != nil {
		t.Fatal(err)
	}
	pt, _ := json.Marshal(&receptionEvents.PatientCalledSensitiveV1{TriageReason: "Chest tightness"})
	sealed, err := env.transitEnv.Seal(ctx, pt, aad)
	if err != nil {
		t.Fatal(err)
	}
	openedPT, err := env.transitEnv.Open(ctx, sealed, aad)
	if err != nil {
		t.Fatal(err)
	}
	if string(openedPT) != string(pt) {
		t.Fatalf("sealed payload mismatch: got %s want %s", openedPT, pt)
	}

	// Open & record consultation.
	if err := env.cmdBus.Dispatch(ctx, consultationCmds.OpenConsultationV1{
		ConsultationID: cid,
		EntryID:        eid,
		PatientID:      pid,
		Room:           "Room 2",
		TriageReason:   "Chest tightness",
		OpenedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("open consultation: %v", err)
	}

	secretNotes := "Patient reports intermittent discomfort"
	if err := env.cmdBus.Dispatch(ctx, consultationCmds.RecordConsultationV1{
		ConsultationID:   cid,
		ClinicianID:      "dr-smith",
		ClinicalNotes:    secretNotes,
		DiagnosisSummary: "Observation recommended",
		RecordedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("record consultation: %v", err)
	}

	// Verify plaintext notes are NOT stored in consultation.events.
	var rawEvents string
	if err := testPool.QueryRow(ctx, `SELECT string_agg(payload::text, ' ') FROM consultation.events WHERE stream_id = $1`, cid.String()).Scan(&rawEvents); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rawEvents, secretNotes) {
		t.Fatalf("plaintext clinical notes leaked into consultation.events")
	}

	// Erase patient in consultation using single-aggregate EraseConsultationDataV1 + DestroyPatientKeyV1.
	if err := env.cmdBus.Dispatch(ctx, consultationCmds.EraseConsultationDataV1{
		ConsultationID: cid,
		Reason:         "gdpr_erasure",
		ErasedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("erase consultation data: %v", err)
	}
	if err := env.cmdBus.Dispatch(ctx, consultationCmds.DestroyPatientKeyV1{
		PatientID: pid,
	}); err != nil {
		t.Fatalf("destroy patient key: %v", err)
	}

	dto, err := query.Execute[consultationQueries.ConsultationDTO](ctx, env.queryBus, consultationQueries.GetConsultationV1{ConsultationID: cid})
	if err != nil {
		t.Fatalf("get consultation after erasure: %v", err)
	}
	if dto.Status != "erased" || dto.ClinicalNotes != "" || dto.DiagnosisSummary != "" || dto.TriageReason != "" {
		t.Fatalf("expected erased & scrubbed consultation, got %+v", dto)
	}

	// Late OpenConsultation for erased patient is rejected cleanly.
	err = env.cmdBus.Dispatch(ctx, consultationCmds.OpenConsultationV1{
		ConsultationID: uuid.New(),
		EntryID:        uuid.New(),
		PatientID:      pid,
		Room:           "Room 3",
		TriageReason:   "Late replay",
		OpenedAt:       time.Now().UTC(),
	})
	if !errors.Is(err, consultationPub.ErrPatientErased) {
		t.Fatalf("expected ErrPatientErased on late event, got %v", err)
	}
}
