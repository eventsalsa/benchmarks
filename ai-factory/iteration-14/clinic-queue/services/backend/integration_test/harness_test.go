//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	condomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	coneventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	coneventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	concqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	conpersist "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	consub "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	recdomain "github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	receventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	receventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	recpersist "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recsub "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/subscribers"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

var (
	testDBHost   string
	testDBPort   string
	testAdminDSN string
	testRec      *choreo.Recorder
)

const (
	testDBName       = "clinic_queue"
	testKEKBase64    = "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE="
	testBidxB64      = "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXowMTIzNDU="
	testKioskHashB64 = "a2lvc2stY3JlZGVudGlhbC1oYXNoLWtleS0zMmJ5dGVzISE="
	testJWTSec       = "integration-jwt-signing-secret-at-least-32-bytes"
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pgC, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase(testDBName),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}

	host, err := pgC.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres host: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	port, err := pgC.MappedPort(ctx, "5432")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres port: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	testDBHost = host
	testDBPort = port.Port()

	adminDSN, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres dsn: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	testAdminDSN = adminDSN

	if err := provisionRoles(ctx, adminDSN); err != nil {
		fmt.Fprintf(os.Stderr, "provision roles: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}

	migratorDSN := fmt.Sprintf("postgres://app_migrator:migrator_pw@%s:%s/%s?sslmode=disable", testDBHost, testDBPort, testDBName)
	if err := runMigrations(ctx, migratorDSN); err != nil {
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}

	rec, err := choreo.NewRecorder()
	if err != nil {
		fmt.Fprintf(os.Stderr, "new choreo recorder: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	testRec = rec

	code := m.Run()

	if out := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); out != "" {
		if err := testRec.WriteSnapshotOrRaw(out, choreo.WithPruneSupersededRetries()); err != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace %s: %v\n", out, err)
			code = 1
		}
	}
	_ = pgC.Terminate(ctx)
	os.Exit(code)
}

func provisionRoles(ctx context.Context, adminDSN string) error {
	pool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	sql := fmt.Sprintf(`
REVOKE ALL ON SCHEMA public FROM PUBLIC;
CREATE ROLE app_migrator LOGIN CREATEROLE PASSWORD 'migrator_pw';
CREATE ROLE app_rw LOGIN NOINHERIT PASSWORD 'app_rw_pw';
CREATE ROLE app_ro LOGIN NOINHERIT PASSWORD 'app_ro_pw';
CREATE ROLE reception_worker LOGIN INHERIT PASSWORD 'rec_worker_pw';
CREATE ROLE consultations_worker LOGIN INHERIT PASSWORD 'con_worker_pw';
GRANT CONNECT, CREATE ON DATABASE %s TO app_migrator;
GRANT USAGE, CREATE ON SCHEMA public TO app_migrator;
GRANT CONNECT ON DATABASE %s TO app_rw, app_ro, reception_worker, consultations_worker;
`, pgx.Identifier{testDBName}.Sanitize(), pgx.Identifier{testDBName}.Sanitize())
	_, err = pool.Exec(ctx, sql)
	return err
}

func runMigrations(ctx context.Context, migratorDSN string) error {
	db, err := goose.OpenDBWithDriver("pgx", migratorDSN)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	for _, bc := range []string{"reception", "consultations"} {
		dir := filepath.Join("..", "internal", "component", bc, "infra", "migrations")
		goose.SetTableName("public.goose_db_version_" + bc)
		if err := goose.UpContext(ctx, db, dir); err != nil {
			return fmt.Errorf("migrate %s: %w", bc, err)
		}
	}
	return nil
}

type capturedContract struct {
	topic   string
	traceID string
	eventID string
	aclCtx  context.Context
}

type tracingReceptionOutbox struct {
	inner recpersist.OutboxWriter
	rec   *choreo.Recorder
	mu    sync.Mutex
	sent  []capturedContract
}

func (o *tracingReceptionOutbox) PublishPatientCalledV1(ctx context.Context, tx pgx.Tx, queueEntryID, patientID, calledBy string, calledAt time.Time) error {
	evCtx := ctx
	if preCtx, ok := trace.StateEventContext(ctx, "PatientCalled"); ok {
		evCtx = preCtx
	}
	return trace.RunOutboundContract(evCtx, o.rec, "reception", recpublic.TopicPatientCalledV1, "PatientCalled Legacy Outbound ACL", func(v1Ctx context.Context) error {
		v1St, _ := choreo.TraceStateFromContext(v1Ctx)
		if err := o.inner.PublishPatientCalledV1(v1Ctx, tx, queueEntryID, patientID, calledBy, calledAt); err != nil {
			return err
		}
		o.mu.Lock()
		o.sent = append(o.sent, capturedContract{
			topic:   recpublic.TopicPatientCalledV1,
			traceID: v1St.TraceID,
			eventID: v1St.CurrentStepID,
			aclCtx:  v1Ctx,
		})
		o.mu.Unlock()
		return nil
	})
}

func (o *tracingReceptionOutbox) PublishPatientCalledV2(ctx context.Context, tx pgx.Tx, queueEntryID, patientID, calledBy string, calledAt time.Time, priority string) error {
	evCtx := ctx
	if preCtx, ok := trace.StateEventContext(ctx, "PatientCalled"); ok {
		evCtx = preCtx
	}
	return trace.RunOutboundContract(evCtx, o.rec, "reception", recpublic.TopicPatientCalledV2, "PatientCalled Outbound ACL", func(v2Ctx context.Context) error {
		v2St, _ := choreo.TraceStateFromContext(v2Ctx)
		if err := o.inner.PublishPatientCalledV2(v2Ctx, tx, queueEntryID, patientID, calledBy, calledAt, priority); err != nil {
			return err
		}
		o.mu.Lock()
		o.sent = append(o.sent, capturedContract{
			topic:   recpublic.TopicPatientCalledV2,
			traceID: v2St.TraceID,
			eventID: v2St.CurrentStepID,
			aclCtx:  v2Ctx,
		})
		o.mu.Unlock()
		return nil
	})
}

func (o *tracingReceptionOutbox) PublishPatientErased(ctx context.Context, tx pgx.Tx, patientID string, erasedAt time.Time) error {
	evCtx := ctx
	if preCtx, ok := trace.StateEventContext(ctx, "PatientPersonalDataErased"); ok {
		evCtx = preCtx
	}
	return trace.RunOutboundContract(evCtx, o.rec, "reception", recpublic.TopicPatientErasedV1, "PatientErased Outbound ACL", func(ieCtx context.Context) error {
		st, _ := choreo.TraceStateFromContext(ieCtx)
		if err := o.inner.PublishPatientErased(ieCtx, tx, patientID, erasedAt); err != nil {
			return err
		}
		o.mu.Lock()
		o.sent = append(o.sent, capturedContract{
			topic:   recpublic.TopicPatientErasedV1,
			traceID: st.TraceID,
			eventID: st.CurrentStepID,
			aclCtx:  ieCtx,
		})
		o.mu.Unlock()
		return nil
	})
}

type tracingConsultationsOutbox struct {
	inner conpersist.OutboxWriter
	rec   *choreo.Recorder
	mu    sync.Mutex
	sent  []capturedContract
}

func (o *tracingConsultationsOutbox) PublishReferralRequested(ctx context.Context, tx pgx.Tx, consultationID, queueEntryID, patientID, referralSpecialty, requestedBy string, requestedAt time.Time) error {
	evCtx := ctx
	if preCtx, ok := trace.StateEventContext(ctx, "ReferralRequested"); ok {
		evCtx = preCtx
	}
	return trace.RunOutboundContract(evCtx, o.rec, "consultations", conpublic.TopicReferralRequestedV1, "ReferralRequested Outbound ACL", func(ieCtx context.Context) error {
		st, _ := choreo.TraceStateFromContext(ieCtx)
		if err := o.inner.PublishReferralRequested(ieCtx, tx, consultationID, queueEntryID, patientID, referralSpecialty, requestedBy, requestedAt); err != nil {
			return err
		}
		o.mu.Lock()
		o.sent = append(o.sent, capturedContract{
			topic:   conpublic.TopicReferralRequestedV1,
			traceID: st.TraceID,
			eventID: st.CurrentStepID,
			aclCtx:  ieCtx,
		})
		o.mu.Unlock()
		return nil
	})
}

type testHarness struct {
	pools         *bootstrap.Pools
	enc           *bootstrap.EncryptionBundle
	cmdBus        *command.Bus
	queryBus      *query.Bus
	recOutbox     *tracingReceptionOutbox
	conOutbox     *tracingConsultationsOutbox
	calledV1Sub   *consub.PatientCalledHandler
	calledV2Sub   *consub.PatientCalledV2Handler
	erasedSub     *consub.PatientErasedHandler
	referralSub   *recsub.ReferralRequestedHandler
	rec           *choreo.Recorder
	conStore      *conpersist.ConsultationStore
	privStore     *conpersist.PrivacyStore
	recPatStore   *recpersist.PatientStore
	recQStore     *recpersist.QueueStore
	recKStore     *recpersist.KioskCredentialStore
	recPatQ       *recpersist.PatientQueries
	recQQ         *recpersist.QueueQueries
	recKQ         *recpersist.KioskCredentialQueries
	conQ          *conpersist.ConsultationQueries
	lastRecOffset int64
	lastConOffset int64
}

func newTestHarness(t *testing.T, traced bool) *testHarness {
	t.Helper()
	ctx := context.Background()
	resetDB(t)

	cfg := config.ServerConfig{
		HTTPAddr:               ":8080",
		ReadTimeout:            15 * time.Second,
		ShutdownTimeout:        10 * time.Second,
		AppRWDBURL:             config.NewSecret(fmt.Sprintf("postgres://app_rw:app_rw_pw@%s:%s/%s?sslmode=disable", testDBHost, testDBPort, testDBName)),
		AppRODBURL:             config.NewSecret(fmt.Sprintf("postgres://app_ro:app_ro_pw@%s:%s/%s?sslmode=disable", testDBHost, testDBPort, testDBName)),
		ReceptionWorkerDBURL:   config.NewSecret(fmt.Sprintf("postgres://reception_worker:rec_worker_pw@%s:%s/%s?sslmode=disable", testDBHost, testDBPort, testDBName)),
		ConsultationsWorkerURL: config.NewSecret(fmt.Sprintf("postgres://consultations_worker:con_worker_pw@%s:%s/%s?sslmode=disable", testDBHost, testDBPort, testDBName)),
		NATSURL:                config.NewSecret("nats://127.0.0.1:19121"),
		KEKRingJSON:            config.NewSecret(fmt.Sprintf(`{"kek-v1":%q}`, testKEKBase64)),
		CurrentKEKID:           "kek-v1",
		KEKCacheTTL:            10 * time.Second,
		BlindIndexKey:          config.NewSecret(testBidxB64),
		KioskCredentialHashKey: config.NewSecret(testKioskHashB64),
		JWTSigningKey:          config.NewSecret(testJWTSec),
		JWTIssuer:              "clinic-queue",
		JWTAudience:            "clinic-queue-api",
	}

	pools, err := bootstrap.NewPools(ctx, cfg)
	if err != nil {
		t.Fatalf("NewPools: %v", err)
	}
	t.Cleanup(pools.Close)

	enc, err := bootstrap.NewEncryptionBundle(cfg)
	if err != nil {
		t.Fatalf("NewEncryptionBundle: %v", err)
	}

	var innerMW []command.Middleware
	if traced {
		cmdMW, err := trace.RoutedCommandMiddleware(testRec, resolveCommandBC, trace.WithActorExtractor(func(c context.Context) string {
			if p, ok := auth.PrincipalFromContext(c); ok {
				return string(p.Role)
			}
			return ""
		}))
		if err != nil {
			t.Fatalf("RoutedCommandMiddleware: %v", err)
		}
		innerMW = append(innerMW, cmdMW)
	}

	cmdBus, err := bootstrap.NewCommandBus(innerMW...)
	if err != nil {
		t.Fatalf("NewCommandBus: %v", err)
	}
	queryBus, err := bootstrap.NewQueryBus()
	if err != nil {
		t.Fatalf("NewQueryBus: %v", err)
	}

	rawRecOutbox := recmsg.NewWatermillOutboxWriter(watermill.NopLogger{})
	var recOutboxWriter recpersist.OutboxWriter = rawRecOutbox
	var tracedRecOutbox *tracingReceptionOutbox
	if traced {
		tracedRecOutbox = &tracingReceptionOutbox{inner: rawRecOutbox, rec: testRec}
		recOutboxWriter = tracedRecOutbox
	}

	rawConOutbox := conmsg.NewWatermillOutboxWriter(watermill.NopLogger{})
	var conOutboxWriter conpersist.OutboxWriter = rawConOutbox
	var tracedConOutbox *tracingConsultationsOutbox
	if traced {
		tracedConOutbox = &tracingConsultationsOutbox{inner: rawConOutbox, rec: testRec}
		conOutboxWriter = tracedConOutbox
	}

	var (
		qWrappers   []recpersist.QueueAdapterWrapper
		kWrappers   []recpersist.KioskAdapterWrapper
		conWrappers []conpersist.ConsultationAdapterWrapper
	)
	if traced {
		qWrappers = append(qWrappers, func(a persistence.Adapter[recdomain.QueueEntry, any]) persistence.Adapter[recdomain.QueueEntry, any] {
			return mustWrapAdapter(t, "reception", a, receptionEventName, receptionInlineProjections)
		})
		kWrappers = append(kWrappers, func(a persistence.Adapter[recdomain.KioskCredential, any]) persistence.Adapter[recdomain.KioskCredential, any] {
			return mustWrapAdapter(t, "reception", a, receptionEventName, receptionInlineProjections)
		})
		conWrappers = append(conWrappers, func(a persistence.Adapter[condomain.Consultation, any]) persistence.Adapter[condomain.Consultation, any] {
			return mustWrapAdapter(t, "consultations", a, consultationsEventName, consultationsInlineProjections)
		})
	}

	patStore := recpersist.NewPatientStore(pools.ReceptionRW, enc.Envelope, enc.ReceptionKeys, recpersist.NewBlindIndexer(enc.BlindIndexer), recOutboxWriter, enc.CachingKeyring)
	patQ := recpersist.NewPatientQueries(pools.ReceptionRO, enc.Envelope, enc.ReceptionKeys)
	qStore := recpersist.NewQueueStore(pools.ReceptionRW, recOutboxWriter, qWrappers...)
	qQ := recpersist.NewQueueQueries(pools.ReceptionRO)
	kStore := recpersist.NewKioskCredentialStore(pools.ReceptionRW, enc.KioskCredentialHash, kWrappers...)
	kQ := recpersist.NewKioskCredentialQueries(pools.ReceptionRO)

	conStore := conpersist.NewConsultationStore(pools.ConsultationsRW, enc.Envelope, enc.ConsultationsKeys, conOutboxWriter, conWrappers...)
	privStore := conpersist.NewPrivacyStore(pools.ConsultationsRW, enc.ConsultationsKeys, enc.CachingKeyring)
	conQ := conpersist.NewConsultationQueries(pools.ConsultationsRO, enc.Envelope, enc.ConsultationsKeys)

	patAdapter := patStore.Adapter()
	qAdapter := qStore.Adapter()
	kAdapter := kStore.Adapter()
	conAdapter := conStore.Adapter()
	privAdapter := privStore.Adapter()

	if traced {
		patAdapter = mustWrapAdapter(t, "reception", patAdapter, receptionEventName, receptionInlineProjections)
		privAdapter = mustWrapAdapter(t, "consultations", privAdapter, consultationsEventName, consultationsInlineProjections)
	}

	if err := reccqrs.RegisterPatientHandlers(cmdBus, queryBus, patAdapter, patQ); err != nil {
		t.Fatalf("RegisterPatientHandlers: %v", err)
	}
	if err := reccqrs.RegisterQueueHandlers(cmdBus, queryBus, qStore, qAdapter, qQ); err != nil {
		t.Fatalf("RegisterQueueHandlers: %v", err)
	}
	if err := reccqrs.RegisterKioskCredentialHandlers(cmdBus, queryBus, kStore, kAdapter, kQ); err != nil {
		t.Fatalf("RegisterKioskCredentialHandlers: %v", err)
	}
	if err := concqrs.RegisterConsultationHandlers(cmdBus, queryBus, conStore, conAdapter, privAdapter, conQ); err != nil {
		t.Fatalf("RegisterConsultationHandlers: %v", err)
	}

	_, _ = base64.StdEncoding.DecodeString(testKEKBase64)

	return &testHarness{
		pools:       pools,
		enc:         enc,
		cmdBus:      cmdBus,
		queryBus:    queryBus,
		recOutbox:   tracedRecOutbox,
		conOutbox:   tracedConOutbox,
		calledV1Sub: consub.NewPatientCalledHandler(cmdBus),
		calledV2Sub: consub.NewPatientCalledV2Handler(cmdBus),
		erasedSub:   consub.NewPatientErasedHandler(cmdBus),
		referralSub: recsub.NewReferralRequestedHandler(cmdBus),
		rec:         testRec,
		conStore:    conStore,
		privStore:   privStore,
		recPatStore: patStore,
		recQStore:   qStore,
		recKStore:   kStore,
		recPatQ:     patQ,
		recQQ:       qQ,
		recKQ:       kQ,
		conQ:        conQ,
	}
}

func (h *testHarness) dispatchCallNextAndRelay(t *testing.T, ctx context.Context, clinicDay string) {
	t.Helper()
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CallNextPatient{
		ClinicDay: clinicDay,
		CalledBy:  "clinician-1",
		CalledAt:  timestamppb.New(time.Now().UTC().Truncate(time.Microsecond)),
	})
	if err != nil {
		t.Fatalf("CallNextPatient: %v", err)
	}
	h.relayReceptionOutbox(t, ctx)
}

func (h *testHarness) dispatchEraseAndRelay(t *testing.T, ctx context.Context, patientID string) {
	t.Helper()
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.ErasePatientData{
		PatientId: patientID,
		ErasedAt:  timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		t.Fatalf("ErasePatientData: %v", err)
	}
	h.relayReceptionOutbox(t, ctx)
}

type forwarderEnvelope struct {
	DestinationTopic string            `json:"destination_topic"`
	UUID             string            `json:"uuid"`
	Payload          []byte            `json:"payload"`
	Metadata         map[string]string `json:"metadata"`
}

func (h *testHarness) relayReceptionOutbox(t *testing.T, ctx context.Context) {
	t.Helper()
	rows, err := h.pools.ReceptionWorker.Query(ctx, `
		SELECT "offset", "uuid", "payload", "metadata"
		FROM reception.outbox
		WHERE "offset" > $1
		ORDER BY "offset" ASC
	`, h.lastRecOffset)
	if err != nil {
		t.Fatalf("query reception.outbox: %v", err)
	}
	type outRow struct {
		offset  int64
		msgUUID string
		payload []byte
	}
	var pending []outRow
	for rows.Next() {
		var r outRow
		var meta string
		if sErr := rows.Scan(&r.offset, &r.msgUUID, &r.payload, &meta); sErr != nil {
			rows.Close()
			t.Fatalf("scan reception.outbox: %v", sErr)
		}
		pending = append(pending, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("reception.outbox rows err: %v", err)
	}

	// Process patient_called.v2 ahead of legacy v1 when both are pending in the same batch
	// so the traced ConsultationPrepared event originates from v2 while v1 executes as idempotent no-op.
	var ordered []outRow
	var deferred []outRow
	for _, r := range pending {
		var env forwarderEnvelope
		if err := json.Unmarshal(r.payload, &env); err == nil && env.DestinationTopic == recpublic.TopicPatientCalledV1 {
			deferred = append(deferred, r)
			continue
		}
		ordered = append(ordered, r)
	}
	ordered = append(ordered, deferred...)

	for _, r := range pending {
		if r.offset > h.lastRecOffset {
			h.lastRecOffset = r.offset
		}
	}

	for _, r := range ordered {
		var outer forwarderEnvelope
		if err := json.Unmarshal(r.payload, &outer); err != nil {
			t.Fatalf("unmarshal forwarder envelope: %v", err)
		}
		msg := message.NewMessage(outer.UUID, outer.Payload)
		for k, v := range outer.Metadata {
			msg.Metadata.Set(k, v)
		}

		var contract, aclName, policyName string
		var handle func(*message.Message) error
		switch outer.DestinationTopic {
		case recpublic.TopicPatientCalledV2:
			contract = recpublic.TopicPatientCalledV2
			aclName = "PatientCalled Inbound ACL"
			policyName = "ConsultationIntakePolicy"
			handle = h.calledV2Sub.Handle
		case recpublic.TopicPatientCalledV1:
			contract = recpublic.TopicPatientCalledV1
			aclName = "PatientCalled Legacy Inbound ACL"
			policyName = "ConsultationIntakePolicy"
			handle = h.calledV1Sub.Handle
		case recpublic.TopicPatientErasedV1:
			contract = recpublic.TopicPatientErasedV1
			aclName = "PatientErased Inbound ACL"
			policyName = "ConsultationErasurePolicy"
			handle = h.erasedSub.Handle
		default:
			t.Fatalf("unexpected reception outbox topic %q", outer.DestinationTopic)
		}

		if h.recOutbox == nil {
			msg.SetContext(ctx)
			if err := handle(msg); err != nil {
				t.Fatalf("relay %s: %v", contract, err)
			}
			continue
		}

		h.recOutbox.mu.Lock()
		var outState choreo.TraceState
		for _, s := range h.recOutbox.sent {
			if s.topic == contract {
				outState = choreo.TraceState{TraceID: s.traceID, CurrentStepID: s.eventID}
			}
		}
		h.recOutbox.mu.Unlock()

		// Traced scenarios invoke the primary v2 inbound ACL matching specs/consultations/consultations.choreo.
		// Live v1->v2 and v2->v1 dual-publish dispatch and idempotency are asserted directly in
		// TestUntracedDualPublishOrderingV1ThenV2AndV2ThenV1 (and end-to-end across JetStream in make test-e2e).
		if contract == recpublic.TopicPatientCalledV1 && h.recOutbox != nil {
			continue
		}

		inMeta := map[string]string{
			messaging.MetaTraceID: outState.TraceID,
			messaging.MetaEventID: outState.CurrentStepID,
		}
		if err := trace.RunInboundContract(ctx, h.rec, "consultations", contract, aclName, inMeta, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			polMeta := map[string]string{
				messaging.MetaTraceID: inSt.TraceID,
				messaging.MetaEventID: inSt.CurrentStepID,
			}
			return trace.RunPolicy(inCtx, h.rec, "consultations", policyName, polMeta, func(polCtx context.Context) error {
				msg.SetContext(polCtx)
				return handle(msg)
			})
		}); err != nil {
			t.Fatalf("traced relay %s: %v", contract, err)
		}
	}
}

func (h *testHarness) relayConsultationsOutbox(t *testing.T, ctx context.Context) {
	t.Helper()
	rows, err := h.pools.ConsultationsWorker.Query(ctx, `
		SELECT "offset", "uuid", "payload", "metadata"
		FROM consultations.outbox
		WHERE "offset" > $1
		ORDER BY "offset" ASC
	`, h.lastConOffset)
	if err != nil {
		t.Fatalf("query consultations.outbox: %v", err)
	}
	type outRow struct {
		offset  int64
		msgUUID string
		payload []byte
	}
	var pending []outRow
	for rows.Next() {
		var r outRow
		var meta string
		if sErr := rows.Scan(&r.offset, &r.msgUUID, &r.payload, &meta); sErr != nil {
			rows.Close()
			t.Fatalf("scan consultations.outbox: %v", sErr)
		}
		pending = append(pending, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("consultations.outbox rows err: %v", err)
	}

	for _, r := range pending {
		h.lastConOffset = r.offset
		var outer forwarderEnvelope
		if err := json.Unmarshal(r.payload, &outer); err != nil {
			t.Fatalf("unmarshal consultations forwarder envelope: %v", err)
		}
		msg := message.NewMessage(outer.UUID, outer.Payload)
		for k, v := range outer.Metadata {
			msg.Metadata.Set(k, v)
		}

		if outer.DestinationTopic != conpublic.TopicReferralRequestedV1 {
			t.Fatalf("unexpected consultations outbox topic %q", outer.DestinationTopic)
		}

		if h.conOutbox == nil {
			msg.SetContext(ctx)
			if err := h.referralSub.Handle(msg); err != nil {
				t.Fatalf("relay %s: %v", outer.DestinationTopic, err)
			}
			continue
		}

		h.conOutbox.mu.Lock()
		var outState choreo.TraceState
		for _, s := range h.conOutbox.sent {
			if s.topic == conpublic.TopicReferralRequestedV1 {
				outState = choreo.TraceState{TraceID: s.traceID, CurrentStepID: s.eventID}
			}
		}
		h.conOutbox.mu.Unlock()

		inMeta := map[string]string{
			messaging.MetaTraceID: outState.TraceID,
			messaging.MetaEventID: outState.CurrentStepID,
		}
		if err := trace.RunInboundContract(ctx, h.rec, "reception", conpublic.TopicReferralRequestedV1, "ReferralRequested Inbound ACL", inMeta, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			polMeta := map[string]string{
				messaging.MetaTraceID: inSt.TraceID,
				messaging.MetaEventID: inSt.CurrentStepID,
			}
			return trace.RunPolicy(inCtx, h.rec, "reception", "ReferralTrackingPolicy", polMeta, func(polCtx context.Context) error {
				msg.SetContext(polCtx)
				return h.referralSub.Handle(msg)
			})
		}); err != nil {
			t.Fatalf("traced relay %s: %v", outer.DestinationTopic, err)
		}
	}
}

func resetDB(t *testing.T) {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testAdminDSN)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	defer pool.Close()

	stmts := []string{
		`TRUNCATE TABLE reception.queue_priority_escalations, reception.outbox_offsets, reception.outbox, reception.kiosk_credentials, reception.queue_entries, reception.queue_day_counters, reception.patients, reception.encryption_keys, reception.encryption_keys_tombstones, reception.dlq_entries, reception.dlq_archive, consultations.outbox_offsets, consultations.outbox, consultations.consultation_outcomes, consultations.consultation_notes, consultations.consultations, consultations.patient_privacy_records, consultations.encryption_keys, consultations.encryption_keys_tombstones, consultations.dlq_entries, consultations.dlq_archive RESTART IDENTITY`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(context.Background(), s); err != nil {
			t.Fatalf("resetDB: %v", err)
		}
	}
}

func mustWrapAdapter[S any](
	t *testing.T,
	bc string,
	inner persistence.Adapter[S, any],
	namer func(any) string,
	projs func(string, string, any) []trace.ProjectionStep,
) persistence.Adapter[S, any] {
	t.Helper()
	wrapped, err := trace.WrapStateAdapter(
		testRec,
		bc,
		inner,
		trace.WithStateEventNamer(namer),
		trace.WithStateEventMetadata(func(_ string, ev any) map[string]any {
			switch ev.(type) {
			case receventsv2.PatientCalled, coneventsv2.ConsultationPrepared, coneventsv2.ConsultationCompleted:
				return map[string]any{"eventVersion": 2}
			default:
				return map[string]any{"eventVersion": 1}
			}
		}),
		trace.WithStateInlineProjections(projs),
	)
	if err != nil {
		t.Fatalf("WrapStateAdapter(%s): %v", bc, err)
	}
	return wrapped
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case condomain.PrepareConsultation,
		condomain.EraseConsultationPatientData:
		return "consultations"
	case recdomain.RecordSpecialistReferral:
		return "reception"
	}
	pkg := fmt.Sprintf("%T", cmd)
	if strings.Contains(pkg, "consultations") {
		return "consultations"
	}
	return "reception"
}

func receptionEventName(ev any) string {
	switch ev.(type) {
	case receventsv1.PatientRegistered:
		return "PatientRegistered"
	case receventsv1.PatientPersonalDataErased:
		return "PatientPersonalDataErased"
	case receventsv1.PatientCheckedIn:
		return "PatientCheckedIn"
	case receventsv1.QueueEntryPriorityEscalated:
		return "QueueEntryPriorityEscalated"
	case receventsv1.PatientCalled, receventsv2.PatientCalled:
		return "PatientCalled"
	case receventsv1.QueueEntryCancelled:
		return "QueueEntryCancelled"
	case receventsv1.QueueEntryMarkedNoShow:
		return "QueueEntryMarkedNoShow"
	case receventsv1.SpecialistReferralRecorded:
		return "SpecialistReferralRecorded"
	case receventsv1.KioskCredentialIssued:
		return "KioskCredentialIssued"
	case receventsv1.KioskCredentialVerified:
		return "KioskCredentialVerified"
	default:
		return fmt.Sprintf("%T", ev)
	}
}

func receptionInlineProjections(id, eventName string, _ any) []trace.ProjectionStep {
	switch eventName {
	case "PatientRegistered", "PatientPersonalDataErased":
		return []trace.ProjectionStep{{Name: "patient_summaries", ReadModel: "reception.patient_summaries", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"patient_id": id}}}
	case "PatientCheckedIn", "QueueEntryPriorityEscalated", "PatientCalled", "QueueEntryCancelled", "QueueEntryMarkedNoShow", "SpecialistReferralRecorded":
		return []trace.ProjectionStep{{Name: "queue_board", ReadModel: "reception.queue_board", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"queue_entry_id": id}}}
	case "KioskCredentialIssued", "KioskCredentialVerified":
		return []trace.ProjectionStep{{Name: "kiosk_credentials_view", ReadModel: "reception.kiosk_credentials_view", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"credential_id": id}}}
	default:
		return nil
	}
}

func consultationsEventName(ev any) string {
	switch ev.(type) {
	case coneventsv1.ConsultationPrepared, coneventsv2.ConsultationPrepared:
		return "ConsultationPrepared"
	case coneventsv1.ConsultationStarted:
		return "ConsultationStarted"
	case coneventsv1.ConsultationNoteRecorded:
		return "ConsultationNoteRecorded"
	case coneventsv1.ConsultationOutcomeRecorded:
		return "ConsultationOutcomeRecorded"
	case coneventsv1.ConsultationCompleted, coneventsv2.ConsultationCompleted:
		return "ConsultationCompleted"
	case coneventsv1.ReferralRequested:
		return "ReferralRequested"
	case coneventsv1.ConsultationPatientDataErased:
		return "ConsultationPatientDataErased"
	default:
		return fmt.Sprintf("%T", ev)
	}
}

func consultationsInlineProjections(id, eventName string, _ any) []trace.ProjectionStep {
	switch eventName {
	case "ConsultationPrepared", "ConsultationStarted", "ConsultationOutcomeRecorded", "ConsultationCompleted", "ReferralRequested":
		return []trace.ProjectionStep{{Name: "consultation_summaries", ReadModel: "consultations.consultation_summaries", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"consultation_id": id}}}
	case "ConsultationNoteRecorded":
		return []trace.ProjectionStep{{Name: "consultation_notes", ReadModel: "consultations.consultation_notes", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"consultation_id": id}}}
	case "ConsultationPatientDataErased":
		return []trace.ProjectionStep{
			{Name: "consultation_summaries", ReadModel: "consultations.consultation_summaries", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"patient_id": id}},
			{Name: "consultation_notes", ReadModel: "consultations.consultation_notes", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"patient_id": id}},
		}
	default:
		return nil
	}
}

func actorCtx(slug string, role auth.Role, sub string) context.Context {
	ctx := choreo.WithFlowKey(context.Background(), slug)
	return auth.WithPrincipal(ctx, auth.Principal{Subject: sub, Role: role})
}

func newUUID() string { return uuid.New().String() }
