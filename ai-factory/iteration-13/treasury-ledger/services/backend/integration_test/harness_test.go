//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/fx"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgerdomain "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgereventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	ledgergateways "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/gateways"
	ledgermessaging "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/messaging"
	ledgerprojections "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgerreactors "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/reactors"
	ledgersubscribers "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerpubliceventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transfersdomain "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	transferseventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	transfersgateways "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transfersmessaging "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	transferspersistence "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersprojections "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transfersreactors "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transferspubliceventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/config"
	"github.com/example/treasury-ledger/services/backend/internal/delivery"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

var (
	testPGDSNBase   string
	testNATSURL     string
	testAdminPool   *pgxpool.Pool
	testPGContainer *tcpostgres.PostgresContainer
	testNATSCont    testcontainers.Container
)

const (
	testKEKHex        = "0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"
	testBidxHex       = "201f1e1d1c1b1a191817161514131211100f0e0d0c0b0a090807060504030201"
	testJWTSecret     = "integration-jwt-hs256-secret-0123456789"
	testWebhookSecret = "integration-webhook-hmac-secret-0123456789"
)

func TestMain(m *testing.M) {
	os.Exit(runMain(m))
}

func runMain(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pgCont, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("treasury"),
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
		return 1
	}
	testPGContainer = pgCont

	host, err := pgCont.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres host: %v\n", err)
		return 1
	}
	port, err := pgCont.MappedPort(ctx, "5432")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres port: %v\n", err)
		return 1
	}
	testPGDSNBase = fmt.Sprintf("%s:%s/treasury?sslmode=disable", host, port.Port())

	adminPool, err := pgxpool.New(ctx, "postgres://postgres:postgres@"+testPGDSNBase)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect admin pool: %v\n", err)
		return 1
	}
	testAdminPool = adminPool

	if err = bootstrapRolesAndMigrations(ctx, adminPool); err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap roles/migrations: %v\n", err)
		return 1
	}

	natsCont, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "nats:2-alpine",
			Cmd:          []string{"-js", "-m", "8222"},
			ExposedPorts: []string{"4222/tcp", "8222/tcp"},
			WaitingFor:   wait.ForHTTP("/healthz").WithPort("8222/tcp").WithStartupTimeout(30 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "start nats container: %v\n", err)
		return 1
	}
	testNATSCont = natsCont

	nHost, err := natsCont.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nats host: %v\n", err)
		return 1
	}
	nPort, err := natsCont.MappedPort(ctx, "4222")
	if err != nil {
		fmt.Fprintf(os.Stderr, "nats port: %v\n", err)
		return 1
	}
	testNATSURL = fmt.Sprintf("nats://%s:%s", nHost, nPort.Port())

	if err = bootstrap.EnsureJetStreamStream(testNATSURL); err != nil {
		fmt.Fprintf(os.Stderr, "ensure jetstream stream: %v\n", err)
		return 1
	}

	code := m.Run()

	adminPool.Close()
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cleanupCancel()
	_ = natsCont.Terminate(cleanupCtx)
	_ = pgCont.Terminate(cleanupCtx)
	return code
}

func bootstrapRolesAndMigrations(ctx context.Context, admin *pgxpool.Pool) error {
	sqlStmt := `
		REVOKE ALL ON SCHEMA public FROM PUBLIC;
		CREATE ROLE app_migrator LOGIN CREATEROLE PASSWORD 'migrator_pw';
		GRANT CREATE ON DATABASE treasury TO app_migrator;
		CREATE SCHEMA IF NOT EXISTS migrator AUTHORIZATION app_migrator;
		CREATE ROLE app_rw LOGIN NOINHERIT PASSWORD 'rw_pw';
		CREATE ROLE app_ro LOGIN NOINHERIT PASSWORD 'ro_pw';
		CREATE ROLE transfers_worker LOGIN INHERIT PASSWORD 'tw_pw';
		CREATE ROLE ledger_worker LOGIN INHERIT PASSWORD 'lw_pw';
	`
	if _, err := admin.Exec(ctx, sqlStmt); err != nil {
		return fmt.Errorf("create roles: %w", err)
	}
	return bootstrap.RunMigrations(ctx, "postgres://app_migrator:migrator_pw@"+testPGDSNBase)
}

// --- Test-only choreo trace decorators wrapping real production adapters ---

type tracedProviderGateway struct {
	rec   *choreo.Recorder
	inner transfersgateways.PaymentProviderGateway
}

func (g *tracedProviderGateway) SubmitPayment(ctx context.Context, req transfersdomain.ProviderDispatchRequest) (string, error) {
	var ref string
	err := trace.RunExternalCall(ctx, g.rec, "transfers", "PaymentProviderGateway", func(extCtx context.Context) error {
		var callErr error
		ref, callErr = g.inner.SubmitPayment(extCtx, req)
		return callErr
	}, trace.WithOutboundACL("PaymentProvider Outbound ACL"))
	return ref, err
}

type tracedNotificationService struct {
	rec   *choreo.Recorder
	inner ledgergateways.NotificationService
}

func (s *tracedNotificationService) SendSettlementNotification(ctx context.Context, req ledgerdomain.CustomerNotificationRequest) error {
	return trace.RunExternalCall(ctx, s.rec, "ledger", "NotificationService", func(extCtx context.Context) error {
		return s.inner.SendSettlementNotification(extCtx, req)
	}, trace.WithOutboundACL("Customer Notification Outbound ACL"))
}

type tracedTransferSettledPub struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracedTransferSettledPub) PublishTransferSettled(ctx context.Context, eventID string, ev transferseventsv1.TransferSettled, traceID, causationID string) error {
	return trace.RunOutboundContract(ctx, p.rec, "transfers", transferspubliceventsv1.TopicTransferSettled, "TransferSettled Outbound ACL", func(ieCtx context.Context) error {
		meta := make(map[string]string)
		if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
			meta[cqrsmsg.MetaTraceID] = st.TraceID
			meta[cqrsmsg.MetaEventID] = st.CurrentStepID
		}
		wrapped := &metaInjectingPublisher{inner: p.inner, extraMeta: meta, ctx: ieCtx}
		realPub, err := transfersmessaging.NewNATSTransferSettledPublisher(wrapped)
		if err != nil {
			return err
		}
		return realPub.PublishTransferSettled(ieCtx, eventID, ev, traceID, causationID)
	})
}

type tracedTransferReversedPub struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracedTransferReversedPub) PublishTransferReversed(ctx context.Context, eventID string, ev transferseventsv1.TransferReversed, traceID, causationID string) error {
	return trace.RunOutboundContract(ctx, p.rec, "transfers", transferspubliceventsv1.TopicTransferReversed, "TransferReversed Outbound ACL", func(ieCtx context.Context) error {
		meta := make(map[string]string)
		if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
			meta[cqrsmsg.MetaTraceID] = st.TraceID
			meta[cqrsmsg.MetaEventID] = st.CurrentStepID
		}
		wrapped := &metaInjectingPublisher{inner: p.inner, extraMeta: meta, ctx: ieCtx}
		realPub, err := transfersmessaging.NewNATSTransferReversedPublisher(wrapped)
		if err != nil {
			return err
		}
		return realPub.PublishTransferReversed(ieCtx, eventID, ev, traceID, causationID)
	})
}

type tracedJournalEntryPub struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracedJournalEntryPub) PublishJournalEntryPosted(ctx context.Context, eventID string, ev ledgereventsv1.JournalEntryPosted, traceID, causationID string) error {
	return trace.RunOutboundContract(ctx, p.rec, "ledger", ledgerpubliceventsv1.TopicJournalEntryPosted, "JournalEntryPosted Outbound ACL", func(ieCtx context.Context) error {
		meta := make(map[string]string)
		if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
			meta[cqrsmsg.MetaTraceID] = st.TraceID
			meta[cqrsmsg.MetaEventID] = st.CurrentStepID
		}
		wrapped := &metaInjectingPublisher{inner: p.inner, extraMeta: meta, ctx: ieCtx}
		realPub, err := ledgermessaging.NewNATSJournalEntryPostedPublisher(wrapped)
		if err != nil {
			return err
		}
		return realPub.PublishJournalEntryPosted(ieCtx, eventID, ev, traceID, causationID)
	})
}

type tracedJournalEntryReversedPub struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracedJournalEntryReversedPub) PublishJournalEntryReversed(ctx context.Context, eventID string, ev ledgereventsv1.ReversalJournalEntryPosted, traceID, causationID string) error {
	return trace.RunOutboundContract(ctx, p.rec, "ledger", ledgerpubliceventsv1.TopicJournalEntryReversed, "JournalEntryReversed Outbound ACL", func(ieCtx context.Context) error {
		meta := make(map[string]string)
		if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
			meta[cqrsmsg.MetaTraceID] = st.TraceID
			meta[cqrsmsg.MetaEventID] = st.CurrentStepID
		}
		wrapped := &metaInjectingPublisher{inner: p.inner, extraMeta: meta, ctx: ieCtx}
		realPub, err := ledgermessaging.NewNATSJournalEntryReversedPublisher(wrapped)
		if err != nil {
			return err
		}
		return realPub.PublishJournalEntryReversed(ieCtx, eventID, ev, traceID, causationID)
	})
}

type metaInjectingPublisher struct {
	inner     message.Publisher
	extraMeta map[string]string
	ctx       context.Context
}

func (m *metaInjectingPublisher) Publish(topic string, msgs ...*message.Message) error {
	for _, msg := range msgs {
		for k, v := range m.extraMeta {
			if v != "" {
				msg.Metadata.Set(k, v)
			}
		}
		if m.ctx != nil {
			msg.SetContext(m.ctx)
		}
	}
	return m.inner.Publish(topic, msgs...)
}

func (m *metaInjectingPublisher) Close() error { return m.inner.Close() }

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case *transferscommandsv1.CreateTransfer,
		*transferscommandsv1.ApproveTransfer,
		*transferscommandsv1.RejectTransfer,
		*transferscommandsv1.ReverseTransfer,
		*transferscommandsv1.CancelTransfer,
		*transferscommandsv1.SettleTransfer,
		*transferscommandsv1.FailTransfer,
		transfersdomain.SubmitTransfer:
		return "transfers"
	case *ledgercommandsv1.OpenAccount,
		*ledgercommandsv1.FreezeAccount,
		*ledgercommandsv1.CloseAccount,
		ledgerdomain.PostJournalEntry,
		ledgerdomain.PostReversalJournalEntry:
		return "ledger"
	default:
		return ""
	}
}

func commandName(cmd any) string {
	t := reflect.TypeOf(cmd)
	if t == nil {
		return ""
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

type testEnv struct {
	rec             *choreo.Recorder
	apiServer       *httptest.Server
	providerSrv     *httptest.Server
	notifierSrv     *httptest.Server
	rwPool          *pgxpool.Pool
	roPool          *pgxpool.Pool
	transfersPool   *pgxpool.Pool
	ledgerPool      *pgxpool.Pool
	natsPub         message.Publisher
	natsSub         message.Subscriber
	natsReversalSub message.Subscriber
	cancelWorker    context.CancelFunc
	workerDone      chan error
	fxApp           *fx.App
	cmdBus          *command.Bus
	queryBus        *query.Bus
	transfersWiring *bootstrap.TransfersWiring
	ledgerWiring    *bootstrap.LedgerWiring

	// Controllable mock behavior
	mu             sync.Mutex
	failNotifier   atomic.Bool
	notifCalls     []map[string]any
	providerCalls  []map[string]any
	providerSeq    atomic.Int64
	providerHoldCh map[string]chan struct{} // keyed by transfer_id
}

type filteredInlineProjection struct {
	traced cqrspostgres.Projection
	inner  cqrspostgres.Projection
	allow  map[string]bool
}

func (f *filteredInlineProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if f.allow[pe.EventType] {
		return f.traced.Handle(ctx, tx, pe)
	}
	return f.inner.Handle(ctx, tx, pe)
}

// guardedProviderDispatchReactor observes the real ProviderDispatchPolicy while
// only emitting a choreography policy span when the .choreo trigger guard holds
// (TransferApproved, or TransferCreated with RequiresApproval == false).
type guardedProviderDispatchReactor struct {
	pool   *pgxpool.Pool
	codec  *transferspersistence.EventCodec
	traced consumer.Reactor
	inner  consumer.Reactor
}

func (r *guardedProviderDispatchReactor) Name() string { return r.inner.Name() }

func (r *guardedProviderDispatchReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType == "TransferCreated" {
		decoded, err := r.codec.Decode(ctx, r.pool, []store.PersistedEvent{pe})
		if err == nil && len(decoded) == 1 {
			if ev, ok := decoded[0].(transferseventsv2.TransferCreated); ok && !transfersdomain.ShouldDispatchOnCreate(ev) {
				// Guard is false: run real production reactor without emitting policy span.
				return r.inner.React(ctx, pe)
			}
		}
	}
	return r.traced.React(ctx, pe)
}

// firstAttemptTracedReactor wraps a consumer.Reactor so retries of the exact same
// persisted EventID still execute the real production reactor (and hit DLQ on
// exhaustion) without duplicating identical policy spans in the choreography trace.
type firstAttemptTracedReactor struct {
	traced consumer.Reactor
	inner  consumer.Reactor
	mu     sync.Mutex
	seen   map[string]bool
}

func (r *firstAttemptTracedReactor) Name() string { return r.inner.Name() }

func (r *firstAttemptTracedReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	key := pe.EventID.String()
	r.mu.Lock()
	alreadySeen := r.seen[key]
	if !alreadySeen {
		r.seen[key] = true
	}
	r.mu.Unlock()
	if alreadySeen {
		return r.inner.React(ctx, pe)
	}
	return r.traced.React(ctx, pe)
}

type capturedNATSMsg struct {
	Subject string
	Data    []byte
}

func newTestEnv(t *testing.T, rec *choreo.Recorder, durableSuffix string) *testEnv {
	t.Helper()
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	te := &testEnv{
		rec:            rec,
		providerHoldCh: make(map[string]chan struct{}),
	}

	te.providerSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		txID, _ := payload["transfer_id"].(string)
		te.mu.Lock()
		te.providerCalls = append(te.providerCalls, payload)
		hold := te.providerHoldCh[txID]
		te.mu.Unlock()
		if hold != nil {
			select {
			case <-hold:
			case <-r.Context().Done():
				return
			}
		}
		ref := fmt.Sprintf("prov-ref-%d", te.providerSeq.Add(1))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"provider_ref": ref})
	}))

	te.notifierSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		te.mu.Lock()
		te.notifCalls = append(te.notifCalls, payload)
		te.mu.Unlock()
		if te.failNotifier.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))

	var err error
	te.rwPool, err = bootstrap.OpenPool(ctx, "postgres://app_rw:rw_pw@"+testPGDSNBase, 8)
	if err != nil {
		t.Fatalf("open rw pool: %v", err)
	}
	te.roPool, err = bootstrap.OpenPool(ctx, "postgres://app_ro:ro_pw@"+testPGDSNBase, 8)
	if err != nil {
		t.Fatalf("open ro pool: %v", err)
	}
	te.transfersPool, err = bootstrap.OpenPool(ctx, "postgres://transfers_worker:tw_pw@"+testPGDSNBase, 10)
	if err != nil {
		t.Fatalf("open transfers worker pool: %v", err)
	}
	te.ledgerPool, err = bootstrap.OpenPool(ctx, "postgres://ledger_worker:lw_pw@"+testPGDSNBase, 10)
	if err != nil {
		t.Fatalf("open ledger worker pool: %v", err)
	}

	transfersRW, _ := schemaiso.NewRoleScopedPool(te.rwPool, "transfers_rw")
	transfersRO, _ := schemaiso.NewRoleScopedPool(te.roPool, "transfers_ro")
	ledgerRW, _ := schemaiso.NewRoleScopedPool(te.rwPool, "ledger_rw")
	ledgerRO, _ := schemaiso.NewRoleScopedPool(te.roPool, "ledger_ro")

	kekBytes, _ := hex.DecodeString(testKEKHex)
	bidxBytes, _ := hex.DecodeString(testBidxHex)
	env, err := bootstrap.NewEnvelope(config.KEKConfig{
		ActiveKeyID: "kek-1",
		Keys:        map[string][]byte{"kek-1": kekBytes},
	})
	if err != nil {
		t.Fatalf("new envelope: %v", err)
	}
	hasher, err := bootstrap.NewBlindIndexHasher(bidxBytes)
	if err != nil {
		t.Fatalf("new hasher: %v", err)
	}

	cmdTraceMW, err := trace.RoutedCommandMiddleware(
		rec,
		resolveCommandBC,
		trace.WithCommandNamer(commandName),
		trace.WithActorExtractor(func(c context.Context) string {
			if c.Value(approverPrincipalKey{}) != nil {
				return "TreasuryApprover"
			}
			if c.Value(operatorPrincipalKey{}) != nil {
				return "TreasuryOperator"
			}
			if p, ok := delivery.PrincipalFromContext(c); ok && p.Subject != "" {
				for _, r := range p.Roles {
					if r == delivery.RoleTreasuryApprover {
						return "TreasuryApprover"
					}
					if r == delivery.RoleTreasuryOperator {
						return "TreasuryOperator"
					}
				}
			}
			return ""
		}),
	)
	if err != nil {
		t.Fatalf("new command trace mw: %v", err)
	}

	var (
		transfersWiring *bootstrap.TransfersWiring
		ledgerWiring    *bootstrap.LedgerWiring
	)
	te.fxApp = fx.New(
		fx.NopLogger,
		fx.Supply(env, hasher),
		fx.Provide(
			fx.Annotate(func() cqrspostgres.TxBeginner { return transfersRW }, fx.ResultTags(`name:"transfers_rw_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return transfersRO }, fx.ResultTags(`name:"transfers_ro_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return ledgerRW }, fx.ResultTags(`name:"ledger_rw_db"`)),
			fx.Annotate(func() cqrspostgres.TxBeginner { return ledgerRO }, fx.ResultTags(`name:"ledger_ro_db"`)),
			fx.Annotate(func() int { return 10 }, fx.ResultTags(`name:"transfer_snapshot_every"`)),
			fx.Annotate(func() int64 { return 1_000_000 }, fx.ResultTags(`name:"transfer_approval_threshold_minor"`)),
			fx.Annotate(func() int { return 20 }, fx.ResultTags(`name:"account_snapshot_every"`)),
			fx.Annotate(func() int { return 10 }, fx.ResultTags(`name:"journal_snapshot_every"`)),
			fx.Annotate(func() command.Middleware { return cmdTraceMW }, fx.ResultTags(bootstrap.InnerCommandMiddlewareGroup)),
			bootstrap.NewCommandBus,
			bootstrap.NewQueryBus,
		),
		bootstrap.TransfersModule,
		bootstrap.LedgerModule,
		// Test-only choreo decorators wrapping real production EventStores & inline projections
		fx.Decorate(fx.Annotate(
			func(s store.EventStore) store.EventStore {
				return trace.WrapEventStore(rec, "transfers", s)
			},
			fx.ParamTags(`name:"transfers_event_store"`),
			fx.ResultTags(`name:"transfers_event_store"`),
		)),
		fx.Decorate(fx.Annotate(
			func(s store.EventStore) store.EventStore {
				return trace.WrapEventStore(rec, "ledger", s)
			},
			fx.ParamTags(`name:"ledger_event_store"`),
			fx.ResultTags(`name:"ledger_event_store"`),
		)),
		fx.Decorate(fx.Annotate(
			func(p cqrspostgres.Projection) (cqrspostgres.Projection, error) {
				return trace.WrapInlineProjection(rec, "transfers", "transfers.transfer_summaries", p, trace.WithProjectionName("transfer_summaries"))
			},
			fx.ParamTags(`name:"transfer_summaries_proj"`),
			fx.ResultTags(`name:"transfer_summaries_proj"`),
		)),
		fx.Decorate(fx.Annotate(
			func(p cqrspostgres.Projection) (cqrspostgres.Projection, error) {
				return trace.WrapInlineProjection(rec, "ledger", "ledger.account_summaries", p, trace.WithProjectionName("account_summaries"))
			},
			fx.ParamTags(`name:"account_summaries_proj"`),
			fx.ResultTags(`name:"account_summaries_proj"`),
		)),
		fx.Decorate(fx.Annotate(
			func(p cqrspostgres.Projection) (cqrspostgres.Projection, error) {
				traced, wrapErr := trace.WrapInlineProjection(rec, "ledger", "ledger.account_balances", p, trace.WithProjectionName("account_balances"))
				if wrapErr != nil {
					return nil, wrapErr
				}
				return &filteredInlineProjection{
					traced: traced,
					inner:  p,
					allow: map[string]bool{
						"AccountOpened":              true,
						"JournalEntryPosted":         true,
						"ReversalJournalEntryPosted": true,
					},
				}, nil
			},
			fx.ParamTags(`name:"account_balances_proj"`),
			fx.ResultTags(`name:"account_balances_proj"`),
		)),
		fx.Decorate(fx.Annotate(
			func(p cqrspostgres.Projection) (cqrspostgres.Projection, error) {
				return trace.WrapInlineProjection(rec, "ledger", "ledger.ledger_entries", p, trace.WithProjectionName("ledger_entries"))
			},
			fx.ParamTags(`name:"ledger_entries_proj"`),
			fx.ResultTags(`name:"ledger_entries_proj"`),
		)),
		fx.Populate(&te.cmdBus, &te.queryBus, &transfersWiring, &ledgerWiring),
	)
	if err = te.fxApp.Start(ctx); err != nil {
		t.Fatalf("start fx app: %v", err)
	}
	te.transfersWiring = transfersWiring
	te.ledgerWiring = ledgerWiring

	te.natsPub, err = bootstrap.NewNATSPublisher(testNATSURL, logger)
	if err != nil {
		t.Fatalf("new nats pub: %v", err)
	}
	te.natsSub, err = bootstrap.NewNATSSubscriber(testNATSURL, "it_ledger_"+durableSuffix, logger)
	if err != nil {
		t.Fatalf("new nats sub: %v", err)
	}
	te.natsReversalSub, err = bootstrap.NewNATSSubscriber(testNATSURL, "it_ledger_rev_"+durableSuffix, logger)
	if err != nil {
		t.Fatalf("new nats reversal sub: %v", err)
	}

	// Build real HTTP gateways and wrap with trace.RunExternalCall
	realProvGW, err := transfersgateways.NewHTTPPaymentProviderGateway(te.providerSrv.URL, te.providerSrv.Client().Transport, 5*time.Second)
	if err != nil {
		t.Fatalf("new provider gw: %v", err)
	}
	realNotifGW, err := ledgergateways.NewHTTPNotificationService(te.notifierSrv.URL, te.notifierSrv.Client().Transport, 5*time.Second)
	if err != nil {
		t.Fatalf("new notifier gw: %v", err)
	}

	provPolicyReal, err := transfersreactors.NewProviderDispatchPolicy(te.transfersPool, transfersWiring.RawStore, transfersWiring.EventCodec, &tracedProviderGateway{rec: rec, inner: realProvGW}, te.cmdBus)
	if err != nil {
		t.Fatalf("new provider policy: %v", err)
	}
	provPolicyTraced, err := trace.WrapReactor(rec, "transfers", provPolicyReal, trace.WithPolicyName("ProviderDispatchPolicy"))
	if err != nil {
		t.Fatalf("wrap provider policy: %v", err)
	}
	provPolicy := &guardedProviderDispatchReactor{
		pool:   te.transfersPool,
		codec:  transfersWiring.EventCodec,
		traced: provPolicyTraced,
		inner:  provPolicyReal,
	}

	settledRelayReal, err := transfersreactors.NewTransferSettledRelay(te.transfersPool, transfersWiring.EventCodec, &tracedTransferSettledPub{rec: rec, inner: te.natsPub})
	if err != nil {
		t.Fatalf("new settled relay: %v", err)
	}
	settledRelay, err := trace.WrapReactor(rec, "transfers", settledRelayReal, trace.WithReactorAsRelay())
	if err != nil {
		t.Fatalf("wrap settled relay: %v", err)
	}

	reversedRelayReal, err := transfersreactors.NewTransferReversedRelay(te.transfersPool, transfersWiring.EventCodec, &tracedTransferReversedPub{rec: rec, inner: te.natsPub})
	if err != nil {
		t.Fatalf("new reversed relay: %v", err)
	}
	reversedRelay, err := trace.WrapReactor(rec, "transfers", reversedRelayReal, trace.WithReactorAsRelay())
	if err != nil {
		t.Fatalf("wrap reversed relay: %v", err)
	}

	transfersDaemon, err := bootstrap.BuildTransfersDaemon(te.transfersPool, transfersWiring.RawStore, provPolicy, settledRelay, reversedRelay, false)
	if err != nil {
		t.Fatalf("build transfers daemon: %v", err)
	}

	notifPolicyReal, err := ledgerreactors.NewCustomerNotificationPolicy(te.ledgerPool, ledgerWiring.EventCodec, &tracedNotificationService{rec: rec, inner: realNotifGW})
	if err != nil {
		t.Fatalf("new notif policy: %v", err)
	}
	notifPolicyTraced, err := trace.WrapReactor(rec, "ledger", notifPolicyReal, trace.WithPolicyName("CustomerNotificationPolicy"))
	if err != nil {
		t.Fatalf("wrap notif policy: %v", err)
	}
	notifPolicy := &firstAttemptTracedReactor{
		traced: notifPolicyTraced,
		inner:  notifPolicyReal,
		seen:   make(map[string]bool),
	}

	journalRelayReal, err := ledgerreactors.NewJournalEntryPostedRelay(te.ledgerPool, ledgerWiring.EventCodec, &tracedJournalEntryPub{rec: rec, inner: te.natsPub})
	if err != nil {
		t.Fatalf("new journal relay: %v", err)
	}
	journalRelay, err := trace.WrapReactor(rec, "ledger", journalRelayReal, trace.WithReactorAsRelay())
	if err != nil {
		t.Fatalf("wrap journal relay: %v", err)
	}

	journalReversedRelayReal, err := ledgerreactors.NewJournalEntryReversedRelay(te.ledgerPool, ledgerWiring.EventCodec, &tracedJournalEntryReversedPub{rec: rec, inner: te.natsPub})
	if err != nil {
		t.Fatalf("new journal reversed relay: %v", err)
	}
	journalReversedRelay, err := trace.WrapReactor(rec, "ledger", journalReversedRelayReal, trace.WithReactorAsRelay())
	if err != nil {
		t.Fatalf("wrap journal reversed relay: %v", err)
	}

	ledgerDaemon, err := bootstrap.BuildLedgerDaemon(te.ledgerPool, ledgerWiring.RawStore, notifPolicy, journalRelay, journalReversedRelay, false)
	if err != nil {
		t.Fatalf("build ledger daemon: %v", err)
	}

	realSettlementHandler, err := ledgersubscribers.NewSettlementLedgerHandler(te.cmdBus)
	if err != nil {
		t.Fatalf("new settlement handler: %v", err)
	}
	tracedSettlementFn := func(msg *message.Message) error {
		return trace.RunInboundContract(
			msg.Context(), rec, "ledger",
			transferspubliceventsv1.TopicTransferSettled,
			"Ledger Settlement Inbound ACL",
			msg.Metadata,
			func(inCtx context.Context) error {
				inSt, ok := choreo.TraceStateFromContext(inCtx)
				if !ok {
					// Untraced/malformed message (e.g. DLQ probe) goes straight to real handler.
					return realSettlementHandler.HandleMessage(msg)
				}
				policyMeta := map[string]string{
					cqrsmsg.MetaTraceID: inSt.TraceID,
					cqrsmsg.MetaEventID: inSt.CurrentStepID,
				}
				return trace.RunPolicy(inCtx, rec, "ledger", "SettlementLedgerPolicy", policyMeta, func(polCtx context.Context) error {
					c := msg.Copy()
					c.SetContext(polCtx)
					return realSettlementHandler.HandleMessage(c)
				})
			},
		)
	}
	realReversalHandler, err := ledgersubscribers.NewReversalLedgerHandler(te.cmdBus)
	if err != nil {
		t.Fatalf("new reversal handler: %v", err)
	}
	tracedReversalFn := func(msg *message.Message) error {
		return trace.RunInboundContract(
			msg.Context(), rec, "ledger",
			transferspubliceventsv1.TopicTransferReversed,
			"Ledger Reversal Inbound ACL",
			msg.Metadata,
			func(inCtx context.Context) error {
				inSt, ok := choreo.TraceStateFromContext(inCtx)
				if !ok {
					return realReversalHandler.HandleMessage(msg)
				}
				policyMeta := map[string]string{
					cqrsmsg.MetaTraceID: inSt.TraceID,
					cqrsmsg.MetaEventID: inSt.CurrentStepID,
				}
				return trace.RunPolicy(inCtx, rec, "ledger", "ReversalLedgerPolicy", policyMeta, func(polCtx context.Context) error {
					c := msg.Copy()
					c.SetContext(polCtx)
					return realReversalHandler.HandleMessage(c)
				})
			},
		)
	}
	router, err := bootstrap.BuildSubscriberRouter(te.ledgerPool, te.natsSub, tracedSettlementFn, te.natsReversalSub, tracedReversalFn, logger)
	if err != nil {
		t.Fatalf("build subscriber router: %v", err)
	}

	runtime := &bootstrap.WorkerRuntime{
		TransfersDaemon: transfersDaemon,
		LedgerDaemon:    ledgerDaemon,
		Router:          router,
		Logger:          logger,
	}

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	te.cancelWorker = cancelWorker
	te.workerDone = make(chan error, 1)
	go func() {
		te.workerDone <- runtime.Run(workerCtx)
	}()

	// Wait for daemons and router to be ready before seeding traffic.
	readyCtx, cancelReady := context.WithTimeout(ctx, 15*time.Second)
	defer cancelReady()
	if err = transfersDaemon.WaitReady(readyCtx); err != nil {
		t.Fatalf("transfers daemon not ready: %v", err)
	}
	if err = ledgerDaemon.WaitReady(readyCtx); err != nil {
		t.Fatalf("ledger daemon not ready: %v", err)
	}
	<-router.Running()

	// Build real HTTP API server wrapping webhook with trace.RunInboundExternal.
	secHandler, err := delivery.NewSecurityHandler(delivery.JWTConfig{HS256Secret: []byte(testJWTSecret)})
	if err != nil {
		t.Fatalf("new sec handler: %v", err)
	}
	webhookHandler, err := delivery.NewWebhookHandler([]byte(testWebhookSecret), 5*time.Minute, te.cmdBus)
	if err != nil {
		t.Fatalf("new webhook handler: %v", err)
	}
	apiHandler := delivery.NewHandler(te.cmdBus, te.queryBus, nil)
	httpMux, err := delivery.NewHTTPHandler(apiHandler, secHandler, webhookHandler)
	if err != nil {
		t.Fatalf("new http mux: %v", err)
	}
	te.apiServer = httptest.NewServer(httpMux)

	// Silence unused package warnings for projections referenced via bootstrap.
	var _ = ledgerprojections.NewAccountSummariesProjection
	var _ = transfersprojections.NewTransferSummariesProjection

	t.Cleanup(func() {
		te.apiServer.Close()
		te.cancelWorker()
		te.mu.Lock()
		for id, ch := range te.providerHoldCh {
			close(ch)
			delete(te.providerHoldCh, id)
		}
		te.mu.Unlock()
		select {
		case <-te.workerDone:
		case <-time.After(10 * time.Second):
		}
		_ = te.natsReversalSub.Close()
		_ = te.natsSub.Close()
		_ = te.natsPub.Close()
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()
		_ = te.fxApp.Stop(stopCtx)
		te.rwPool.Close()
		te.roPool.Close()
		te.transfersPool.Close()
		te.ledgerPool.Close()
		te.providerSrv.Close()
		te.notifierSrv.Close()
	})
	return te
}

func (te *testEnv) callSignedWebhook(t *testing.T, ctx context.Context, payload map[string]any) int {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal webhook: %v", err)
	}
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	sig := hex.EncodeToString(delivery.ComputeWebhookMAC([]byte(testWebhookSecret), ts, raw))

	wh, err := delivery.NewWebhookHandler([]byte(testWebhookSecret), 5*time.Minute, te.cmdBus)
	if err != nil {
		t.Fatalf("new webhook handler: %v", err)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider/settlement", bytes.NewReader(raw))
	req.Header.Set(delivery.HeaderSignatureTimestamp, ts)
	req.Header.Set(delivery.HeaderSignatureSHA256, sig)

	_ = trace.RunInboundExternal(ctx, te.rec, "transfers", "PaymentProvider", func(aclCtx context.Context) error {
		wh.ServeHTTP(rr, req.WithContext(aclCtx))
		return nil
	}, trace.WithInboundACL("PaymentProvider Inbound ACL"))
	return rr.Code
}

func (te *testEnv) operatorCtx(base context.Context) context.Context {
	return context.WithValue(base, operatorPrincipalKey{}, struct{}{})
}

func (te *testEnv) approverCtx(base context.Context) context.Context {
	return context.WithValue(base, approverPrincipalKey{}, struct{}{})
}

type operatorPrincipalKey struct{}
type approverPrincipalKey struct{}

func (te *testEnv) openAccount(t *testing.T, ctx context.Context, owner, accNum, routNum, accType, ccy string) string {
	t.Helper()
	id := uuid.NewString()
	cmd := &ledgercommandsv1.OpenAccount{
		AccountId:     id,
		OwnerName:     owner,
		AccountNumber: accNum,
		RoutingNumber: routNum,
		AccountType:   accType,
		Currency:      ccy,
	}
	if err := te.cmdBus.Dispatch(ctx, cmd); err != nil {
		t.Fatalf("open account: %v", err)
	}
	return id
}

func (te *testEnv) waitUntil(t *testing.T, desc string, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", desc)
}

func (te *testEnv) waitTransferStatus(t *testing.T, transferID, want string) *transfersqueriesv1.TransferSummary {
	t.Helper()
	var summary *transfersqueriesv1.TransferSummary
	te.waitUntil(t, fmt.Sprintf("transfer %s status=%s", transferID, want), 10*time.Second, func() bool {
		s, err := query.Execute[*transfersqueriesv1.TransferSummary](context.Background(), te.queryBus, &transfersqueriesv1.GetTransfer{TransferId: transferID})
		if err != nil {
			return false
		}
		summary = s
		return s.GetStatus() == want
	})
	return summary
}

func (te *testEnv) waitLedgerPosted(t *testing.T, transferID string) *ledgerqueriesv1.ListLedgerEntriesResult {
	t.Helper()
	var res *ledgerqueriesv1.ListLedgerEntriesResult
	te.waitUntil(t, fmt.Sprintf("ledger entries for transfer %s", transferID), 10*time.Second, func() bool {
		r, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](context.Background(), te.queryBus, &ledgerqueriesv1.ListLedgerEntries{TransferId: transferID})
		if err != nil {
			return false
		}
		res = r
		return len(r.GetEntries()) == 2
	})
	return res
}

func (te *testEnv) countNotifications(transferID string) int {
	te.mu.Lock()
	defer te.mu.Unlock()
	count := 0
	for _, m := range te.notifCalls {
		if m["transfer_id"] == transferID {
			count++
		}
	}
	return count
}

func assertNoErrorOrReject(t *testing.T, err error, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("got error %v, want %v", err, target)
	}
}

func captureJetStreamMessages(t *testing.T, topic string) []capturedNATSMsg {
	t.Helper()
	nc, err := nats.Connect(testNATSURL, nats.Timeout(5*time.Second))
	if err != nil {
		t.Fatalf("connect nats for capture: %v", err)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		t.Fatalf("js context: %v", err)
	}
	sub, err := js.SubscribeSync(topic, nats.DeliverAll(), nats.AckNone())
	if err != nil {
		t.Fatalf("subscribe sync %s: %v", topic, err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	var out []capturedNATSMsg
	for {
		msg, err := sub.NextMsg(200 * time.Millisecond)
		if err != nil {
			break
		}
		out = append(out, capturedNATSMsg{Subject: msg.Subject, Data: append([]byte(nil), msg.Data...)})
	}
	return out
}

func assertCanaryAbsentInDB(t *testing.T, canary string) {
	t.Helper()
	ctx := context.Background()
	checks := []struct {
		name string
		sql  string
	}{
		{"transfers.events", `SELECT COUNT(*) FROM transfers.events WHERE encode(payload, 'escape') LIKE '%' || $1 || '%'`},
		{"transfers.snapshots", `SELECT COUNT(*) FROM transfers.snapshots WHERE encode(payload, 'escape') LIKE '%' || $1 || '%'`},
		{"transfers.transfer_summaries", `SELECT COUNT(*) FROM transfers.transfer_summaries WHERE beneficiary_account_last4 LIKE '%' || $1 || '%' OR beneficiary_routing_last4 LIKE '%' || $1 || '%'`},
		{"transfers.dlq_entries", `SELECT COUNT(*) FROM transfers.dlq_entries WHERE COALESCE(encode(payload, 'escape'), '') LIKE '%' || $1 || '%'`},
		{"ledger.events", `SELECT COUNT(*) FROM ledger.events WHERE encode(payload, 'escape') LIKE '%' || $1 || '%'`},
		{"ledger.snapshots", `SELECT COUNT(*) FROM ledger.snapshots WHERE encode(payload, 'escape') LIKE '%' || $1 || '%'`},
		{"ledger.account_summaries", `SELECT COUNT(*) FROM ledger.account_summaries WHERE account_number_last4 LIKE '%' || $1 || '%' OR routing_number_last4 LIKE '%' || $1 || '%' OR COALESCE(account_number_bidx, '') LIKE '%' || $1 || '%'`},
		{"ledger.dlq_entries", `SELECT COUNT(*) FROM ledger.dlq_entries WHERE COALESCE(encode(payload, 'escape'), '') LIKE '%' || $1 || '%'`},
	}
	for _, c := range checks {
		var n int
		if err := testAdminPool.QueryRow(ctx, c.sql, canary).Scan(&n); err != nil {
			t.Fatalf("canary scan %s: %v", c.name, err)
		}
		if n != 0 {
			t.Fatalf("PLAINTEXT CANARY LEAKED in %s (%d rows matched)", c.name, n)
		}
	}
}

func containsBytes(haystack []byte, needle string) bool {
	return strings.Contains(string(haystack), needle)
}

var (
	_ = ledgerpublic.ErrAccountNotFound
	_ = transferspublic.ErrTransferNotFound
)
