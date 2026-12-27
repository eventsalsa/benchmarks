//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/nats-io/nats.go"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/sync/errgroup"

	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgerdomain "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgermig "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/migrations"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgerreactors "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/reactors"
	ledgersubs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerpbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
	ledgerpbeventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v2"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transfersdomain "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferseventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transfersgw "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transfersmig "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/migrations"
	transferspersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersproj "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transfersreactors "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transferssubs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/subscribers"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery"
	"github.com/example/treasury-ledger/services/backend/internal/shared/broker"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

const testWebhookSecret = "integration-webhook-secret"

var (
	sharedAdminDSN string
	sharedNATSURL  string
	sharedEnv      *testEnv
)

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func actorFromCtx(ctx context.Context) string {
	if a, ok := ctx.Value(actorCtxKey{}).(string); ok && a != "" {
		return a
	}
	if a, ok := delivery.ActorFromContext(ctx); ok && a.Subject != "" {
		return a.Subject
	}
	return ""
}

type testEnv struct {
	rec             *choreo.Recorder
	adminPool       *pgxpool.Pool
	appRWPool       *pgxpool.Pool
	appROPool       *pgxpool.Pool
	transfersWorker *pgxpool.Pool
	ledgerWorker    *pgxpool.Pool

	transfersCmdBus        *command.Bus
	fixtureTransfersCmdBus *command.Bus
	ledgerCmdBus           *command.Bus
	fixtureLedgerCmdBus    *command.Bus
	queryBus               *query.Bus
	webhookHandler         *delivery.SettlementWebhookHandler
	tRT                    *transferscqrs.TransferRuntime
	lRT                    *ledgercqrs.LedgerRuntime
	transfersCodec         *transferspersist.TransferEventCodec
	encBundle              *transferspersist.EncryptionBundle

	providerServer *httptest.Server
	rejectProvider atomic.Bool
	providerCalls  atomic.Int64

	notifiedMu           sync.Mutex
	notifiedMsgs         map[string][]byte
	reversalNotifiedMu   sync.Mutex
	reversalNotifiedMsgs map[string][]byte

	transfersDaemon *consumer.Daemon
	ledgerDaemon    *consumer.Daemon
	router          *message.Router
	pub             message.Publisher
	subs            []message.Subscriber
	cancel          context.CancelFunc
	eg              *errgroup.Group
	natsConn        *nats.Conn
}

type tracedPublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracedPublisher) Publish(topic string, messages ...*message.Message) error {
	for _, msg := range messages {
		if _, ok := choreo.TraceStateFromContext(msg.Context()); !ok {
			if err := p.inner.Publish(topic, msg); err != nil {
				return err
			}
			continue
		}
		var bc, aclName string
		switch topic {
		case transferspublic.TopicTransferSettled:
			bc = "transfers"
			aclName = "TransferSettled Outbound ACL"
		case transferspublic.TopicCustomerNotified:
			bc = "transfers"
			aclName = "CustomerNotified Outbound ACL"
		case transferspublic.TopicTransferReversed:
			bc = "transfers"
			aclName = "TransferReversed Outbound ACL"
		case transferspublic.TopicCustomerReversalNotified:
			bc = "transfers"
			aclName = "CustomerReversalNotified Outbound ACL"
		case ledgerpublic.TopicJournalEntryPosted:
			bc = "ledger"
			aclName = "JournalEntryPosted Outbound ACL"
		case ledgerpublic.TopicJournalEntryPostedV2:
			bc = "ledger"
			aclName = "ReversalPosted Outbound ACL"
		default:
			return p.inner.Publish(topic, msg)
		}
		if err := trace.RunOutboundContract(msg.Context(), p.rec, bc, topic, aclName, func(ieCtx context.Context) error {
			if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
				msg.Metadata.Set(messaging.MetaTraceID, st.TraceID)
				msg.Metadata.Set(messaging.MetaEventID, st.CurrentStepID)
			}
			msg.SetContext(ieCtx)
			return p.inner.Publish(topic, msg)
		}); err != nil {
			return err
		}
	}
	return nil
}

type tracedOnlyReactor struct {
	rec    *choreo.Recorder
	raw    consumer.Reactor
	traced consumer.Reactor
}

func (r *tracedOnlyReactor) Name() string { return r.raw.Name() }

func (r *tracedOnlyReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	if _, ok := r.rec.LookupTraceState("evt:" + pe.EventID.String()); !ok {
		return r.raw.React(ctx, pe)
	}
	return r.traced.React(ctx, pe)
}

type paymentGuardReactor struct {
	rec    *choreo.Recorder
	codec  *transferspersist.TransferEventCodec
	raw    consumer.Reactor
	traced consumer.Reactor
}

func (r *paymentGuardReactor) Name() string { return r.raw.Name() }

func (r *paymentGuardReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	if _, ok := r.rec.LookupTraceState("evt:" + pe.EventID.String()); !ok {
		return r.raw.React(ctx, pe)
	}
	// Observe the declared `when "at or below approval threshold"` guard without altering production execution:
	// high-value TransferInitiated events still execute r.raw.React(ctx, pe) directly (which returns nil cleanly).
	if pe.EventType == "TransferInitiated" {
		if ev, err := r.codec.DecodeRedacted(ctx, pe); err == nil {
			if initEv, ok := ev.(transferseventsv2.TransferInitiated); ok && initEv.RequiresApproval {
				return r.raw.React(ctx, pe)
			}
		}
	}
	return r.traced.React(ctx, pe)
}

func (p *tracedPublisher) Close() error { return p.inner.Close() }

type tracedProviderClient struct {
	rec   *choreo.Recorder
	inner transfersgw.PaymentProviderClient
}

func (c *tracedProviderClient) SubmitTransfer(ctx context.Context, req transfersdomain.PaymentSubmissionRequest) error {
	return trace.RunExternalCall(ctx, c.rec, "transfers", "PaymentProvider", func(extCtx context.Context) error {
		return c.inner.SubmitTransfer(extCtx, req)
	}, trace.WithOutboundACL("PaymentProvider Outbound ACL"))
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("treasury_ledger"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("pgpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	adminDSN, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		os.Exit(1)
	}
	sharedAdminDSN = adminDSN

	natsContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "nats:2.14-alpine",
			Cmd:          []string{"-js", "-m", "8222"},
			ExposedPorts: []string{"4222/tcp", "8222/tcp"},
			WaitingFor:   wait.ForHTTP("/healthz").WithPort("8222/tcp").WithStartupTimeout(30 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "start nats container: %v\n", err)
		os.Exit(1)
	}
	natsHost, err := natsContainer.Host(ctx)
	if err != nil {
		_ = natsContainer.Terminate(ctx)
		_ = pgContainer.Terminate(ctx)
		os.Exit(1)
	}
	natsPort, err := natsContainer.MappedPort(ctx, "4222/tcp")
	if err != nil {
		_ = natsContainer.Terminate(ctx)
		_ = pgContainer.Terminate(ctx)
		os.Exit(1)
	}
	sharedNATSURL = fmt.Sprintf("nats://%s:%s", natsHost, natsPort.Port())

	if err := bootstrapRolesAndMigrations(ctx, adminDSN); err != nil {
		_ = natsContainer.Terminate(ctx)
		_ = pgContainer.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "bootstrap roles/migrations: %v\n", err)
		os.Exit(1)
	}

	env, err := startTestEnv(ctx, pgContainer, adminDSN, sharedNATSURL)
	if err != nil {
		_ = natsContainer.Terminate(ctx)
		_ = pgContainer.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "start test env: %v\n", err)
		os.Exit(1)
	}
	sharedEnv = env

	code := m.Run()

	if traceOut := os.Getenv("CHOREO_TRACE_OUT"); traceOut != "" {
		if err := env.rec.WriteSnapshotOrRaw(traceOut, choreo.WithPruneSupersededRetries()); err != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", err)
			code = 1
		}
	}

	env.close()
	_ = natsContainer.Terminate(ctx)
	_ = pgContainer.Terminate(ctx)
	os.Exit(code)
}

func bootstrapRolesAndMigrations(ctx context.Context, adminDSN string) error {
	pool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	roleSQL := `
REVOKE ALL ON SCHEMA public FROM PUBLIC;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_migrator') THEN
    CREATE ROLE app_migrator LOGIN CREATEROLE PASSWORD 'migpass';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_rw') THEN
    CREATE ROLE app_rw LOGIN NOINHERIT PASSWORD 'rwpass';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_ro') THEN
    CREATE ROLE app_ro LOGIN NOINHERIT PASSWORD 'ropass';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'transfers_worker') THEN
    CREATE ROLE transfers_worker LOGIN INHERIT PASSWORD 'twpass';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ledger_worker') THEN
    CREATE ROLE ledger_worker LOGIN INHERIT PASSWORD 'lwpass';
  END IF;
END
$$;
GRANT CREATE ON DATABASE treasury_ledger TO app_migrator;
`
	if _, err := pool.Exec(ctx, roleSQL); err != nil {
		return fmt.Errorf("create roles: %w", err)
	}

	migDSN, err := replaceCreds(adminDSN, "app_migrator", "migpass")
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", migDSN)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS transfers AUTHORIZATION app_migrator"); err != nil {
		return err
	}
	tProv, err := goose.NewProvider(goose.DialectPostgres, db, transfersmig.Files, goose.WithTableName("transfers.goose_db_version"))
	if err != nil {
		return err
	}
	if _, err := tProv.Up(ctx); err != nil {
		return fmt.Errorf("transfers migrate up: %w", err)
	}

	if _, err := db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS ledger AUTHORIZATION app_migrator"); err != nil {
		return err
	}
	lProv, err := goose.NewProvider(goose.DialectPostgres, db, ledgermig.Files, goose.WithTableName("ledger.goose_db_version"))
	if err != nil {
		return err
	}
	if _, err := lProv.Up(ctx); err != nil {
		return fmt.Errorf("ledger migrate up: %w", err)
	}
	return nil
}

func replaceCreds(dsn, user, pass string) (string, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		user, pass, cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.ConnConfig.Database), nil
}

func startTestEnv(ctx context.Context, _ *tcpostgres.PostgresContainer, adminDSN, natsURL string) (*testEnv, error) {
	rec, err := choreo.NewRecorder()
	if err != nil {
		return nil, err
	}
	if err := broker.EnsureStream(natsURL, broker.DefaultSubjects()); err != nil {
		return nil, err
	}

	rwDSN, _ := replaceCreds(adminDSN, "app_rw", "rwpass")
	roDSN, _ := replaceCreds(adminDSN, "app_ro", "ropass")
	twDSN, _ := replaceCreds(adminDSN, "transfers_worker", "twpass")
	lwDSN, _ := replaceCreds(adminDSN, "ledger_worker", "lwpass")

	adminPool, err := bootstrap.NewPool(ctx, adminDSN, 8, 10*time.Second)
	if err != nil {
		return nil, err
	}
	appRWPool, err := bootstrap.NewPool(ctx, rwDSN, 12, 10*time.Second)
	if err != nil {
		return nil, err
	}
	appROPool, err := bootstrap.NewPool(ctx, roDSN, 12, 10*time.Second)
	if err != nil {
		return nil, err
	}
	twPool, err := bootstrap.NewPool(ctx, twDSN, 12, 10*time.Second)
	if err != nil {
		return nil, err
	}
	lwPool, err := bootstrap.NewPool(ctx, lwDSN, 12, 10*time.Second)
	if err != nil {
		return nil, err
	}

	tRW, _ := schemaiso.NewRoleScopedPool(appRWPool, "transfers_rw")
	tRO, _ := schemaiso.NewRoleScopedPool(appROPool, "transfers_ro")
	lRW, _ := schemaiso.NewRoleScopedPool(appRWPool, "ledger_rw")
	lRO, _ := schemaiso.NewRoleScopedPool(appROPool, "ledger_ro")

	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	enc, err := transferspersist.NewEncryptionBundle("test-kek-v1", map[string][]byte{"test-kek-v1": kek})
	if err != nil {
		return nil, err
	}
	tCodec, err := transferspersist.NewTransferEventCodec(enc.Envelope, enc.KeyStore)
	if err != nil {
		return nil, err
	}

	tRawStore := transferspersist.NewEventStore()
	tTracedStore := trace.WrapEventStore(rec, "transfers", tRawStore)
	tSnapStore, _ := transferspersist.NewSnapshotStore()
	tDLQ, _ := transferspersist.NewDLQ()

	rawSummaryProj, _ := transfersproj.NewTransferSummariesProjection(tCodec)
	tracedSummaryProj, err := trace.WrapInlineProjection(rec, "transfers", "transfers.transfer_summaries", rawSummaryProj, trace.WithProjectionName("transfer_summaries"))
	if err != nil {
		return nil, err
	}
	tRT, err := transferscqrs.NewTransferRuntime(transferscqrs.Dependencies{
		RWDB:           tRW,
		RODB:           tRO,
		EventStore:     tTracedStore,
		SnapshotStore:  tSnapStore,
		Codec:          tCodec,
		Projections:    []cqrspostgres.Projection{tracedSummaryProj},
		KeyStore:       enc.KeyStore,
		Envelope:       enc.Envelope,
		CachingKeyring: enc.CachingKeyring,
		SnapshotEvery:  5,
	})
	if err != nil {
		return nil, err
	}

	lRawStore := ledgerpersist.NewEventStore()
	lTracedStore := trace.WrapEventStore(rec, "ledger", lRawStore)
	lSnapStore, _ := ledgerpersist.NewSnapshotStore()
	lCodec, _ := ledgerpersist.NewEventCodec()
	lDLQ, _ := ledgerpersist.NewDLQ()

	balProj, _ := ledgerproj.NewAccountBalancesProjection()
	entryProj, _ := ledgerproj.NewLedgerEntriesProjection()
	tracedBalProj, err := trace.WrapInlineProjection(rec, "ledger", "ledger.account_balances", balProj, trace.WithProjectionName("account_balances"))
	if err != nil {
		return nil, err
	}
	tracedEntryProj, err := trace.WrapInlineProjection(rec, "ledger", "ledger.ledger_entries", entryProj, trace.WithProjectionName("ledger_entries"))
	if err != nil {
		return nil, err
	}
	lRT, err := ledgercqrs.NewLedgerRuntime(ledgercqrs.Dependencies{
		RWDB:                    lRW,
		RODB:                    lRO,
		EventStore:              lTracedStore,
		StreamReader:            lRawStore,
		SnapshotStore:           lSnapStore,
		Codec:                   lCodec,
		AccountProjections:      []cqrspostgres.Projection{tracedBalProj},
		JournalEntryProjections: []cqrspostgres.Projection{tracedBalProj, tracedEntryProj},
		AccountSnapshotEvery:    10,
		EntrySnapshotEvery:      5,
	})
	if err != nil {
		return nil, err
	}

	tTraceMW, err := trace.CommandMiddleware(rec, "transfers", trace.WithActorExtractor(actorFromCtx))
	if err != nil {
		return nil, err
	}
	lTraceMW, err := trace.CommandMiddleware(rec, "ledger", trace.WithActorExtractor(actorFromCtx))
	if err != nil {
		return nil, err
	}
	tCmdBus, err := bootstrap.NewCommandBus(tTraceMW)
	if err != nil {
		return nil, err
	}
	lCmdBus, err := bootstrap.NewCommandBus(lTraceMW)
	if err != nil {
		return nil, err
	}
	fixtureLedgerCmdBus, err := bootstrap.NewCommandBus()
	if err != nil {
		return nil, err
	}
	fixtureTransfersCmdBus, err := bootstrap.NewCommandBus()
	if err != nil {
		return nil, err
	}
	fixtureTRT, err := transferscqrs.NewTransferRuntime(transferscqrs.Dependencies{
		RWDB:           tRW,
		RODB:           tRO,
		EventStore:     tRawStore,
		SnapshotStore:  tSnapStore,
		Codec:          tCodec,
		Projections:    []cqrspostgres.Projection{rawSummaryProj},
		KeyStore:       enc.KeyStore,
		Envelope:       enc.Envelope,
		CachingKeyring: enc.CachingKeyring,
		SnapshotEvery:  5,
	})
	if err != nil {
		return nil, err
	}
	_ = command.Register[*transferscmdsv1.InitiateTransfer](fixtureTransfersCmdBus, transferscqrs.NewInitiateTransferHandler(fixtureTRT, transfersdomain.DefaultApprovalThresholdMinor))
	fixBalProj, _ := ledgerproj.NewAccountBalancesProjection()
	fixEntryProj, _ := ledgerproj.NewLedgerEntriesProjection()
	fixtureLRT, err := ledgercqrs.NewLedgerRuntime(ledgercqrs.Dependencies{
		RWDB:                    lRW,
		RODB:                    lRO,
		EventStore:              lRawStore,
		SnapshotStore:           lSnapStore,
		Codec:                   lCodec,
		AccountProjections:      []cqrspostgres.Projection{fixBalProj},
		JournalEntryProjections: []cqrspostgres.Projection{fixBalProj, fixEntryProj},
		AccountSnapshotEvery:    10,
		EntrySnapshotEvery:      5,
	})
	if err != nil {
		return nil, err
	}
	fixOpenH, _ := ledgercqrs.NewOpenAccountHandler(fixtureLRT)
	_ = command.Register[*ledgercmdsv1.OpenAccount](fixtureLedgerCmdBus, fixOpenH)
	_ = command.Register[*ledgercmdsv1.PostJournalEntry](fixtureLedgerCmdBus, ledgercqrs.NewPostJournalEntryHandler(fixtureLRT))
	queryBus, err := bootstrap.NewQueryBus()
	if err != nil {
		return nil, err
	}

	// Register handlers.
	_ = command.Register[*transferscmdsv1.InitiateTransfer](tCmdBus, transferscqrs.NewInitiateTransferHandler(tRT, transfersdomain.DefaultApprovalThresholdMinor))
	approveH, _ := transferscqrs.NewApproveTransferHandler(tRT)
	_ = command.Register[*transferscmdsv1.ApproveTransfer](tCmdBus, approveH)
	rejectH, _ := transferscqrs.NewRejectTransferHandler(tRT)
	_ = command.Register[*transferscmdsv1.RejectTransfer](tCmdBus, rejectH)
	reverseH, _ := transferscqrs.NewReverseTransferHandler(tRT)
	_ = command.Register[*transferscmdsv1.ReverseTransfer](tCmdBus, reverseH)
	cbH, _ := transferscqrs.NewRecordSettlementCallbackHandler(tRT)
	_ = command.Register[*transferscmdsv1.RecordSettlementCallback](tCmdBus, cbH)
	cancelH, _ := transferscqrs.NewCancelTransferHandler(tRT)
	_ = command.Register[*transferscmdsv1.CancelTransfer](tCmdBus, cancelH)
	confirmH, _ := transferscqrs.NewConfirmLedgerPostingHandler(tRT)
	_ = command.Register[transfersdomain.ConfirmLedgerPosting](tCmdBus, confirmH)
	confirmRevH, _ := transferscqrs.NewConfirmTransferReversalHandler(tRT)
	_ = command.Register[transfersdomain.ConfirmTransferReversal](tCmdBus, confirmRevH)
	_ = command.Register[*transferscmdsv1.EraseBankDetails](tCmdBus, transferscqrs.NewEraseBankDetailsHandler(tRT))

	openH, _ := ledgercqrs.NewOpenAccountHandler(lRT)
	_ = command.Register[*ledgercmdsv1.OpenAccount](lCmdBus, openH)
	_ = command.Register[*ledgercmdsv1.CloseAccount](lCmdBus, ledgercqrs.NewCloseAccountHandler(lRT))
	_ = command.Register[*ledgercmdsv1.PostJournalEntry](lCmdBus, ledgercqrs.NewPostJournalEntryHandler(lRT))
	_ = command.Register[ledgerdomain.PostJournalEntry](lCmdBus, ledgercqrs.NewPostDomainJournalEntryHandler(lRT))

	_ = query.Register[*transfersqueriesv1.GetTransfer, *transfersqueriesv1.TransferSummary](queryBus, transferscqrs.NewGetTransferHandler(tRO))
	_ = query.Register[*transfersqueriesv1.ListTransfers, *transfersqueriesv1.ListTransfersResponse](queryBus, transferscqrs.NewListTransfersHandler(tRO))
	_ = query.Register[*ledgerqueriesv1.GetAccount, *ledgerqueriesv1.AccountBalance](queryBus, ledgercqrs.NewGetAccountHandler(lRO))
	_ = query.Register[*ledgerqueriesv1.ListAccounts, *ledgerqueriesv1.ListAccountsResponse](queryBus, ledgercqrs.NewListAccountsHandler(lRO))
	_ = query.Register[*ledgerqueriesv1.GetJournalEntry, *ledgerqueriesv1.JournalEntrySummary](queryBus, ledgercqrs.NewGetJournalEntryHandler(lRO))
	_ = query.Register[*ledgerqueriesv1.ListJournalEntries, *ledgerqueriesv1.ListJournalEntriesResponse](queryBus, ledgercqrs.NewListJournalEntriesHandler(lRO))

	env := &testEnv{
		rec:                    rec,
		adminPool:              adminPool,
		appRWPool:              appRWPool,
		appROPool:              appROPool,
		transfersWorker:        twPool,
		ledgerWorker:           lwPool,
		transfersCmdBus:        tCmdBus,
		fixtureTransfersCmdBus: fixtureTransfersCmdBus,
		ledgerCmdBus:           lCmdBus,
		fixtureLedgerCmdBus:    fixtureLedgerCmdBus,
		queryBus:               queryBus,
		tRT:                    tRT,
		lRT:                    fixtureLRT,
		transfersCodec:         tCodec,
		encBundle:              enc,
		notifiedMsgs:           make(map[string][]byte),
		reversalNotifiedMsgs:   make(map[string][]byte),
	}

	env.providerServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.providerCalls.Add(1)
		if env.rejectProvider.Load() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	wh, err := delivery.NewSettlementWebhookHandler(testWebhookSecret, tCmdBus, nil)
	if err != nil {
		return nil, err
	}
	env.webhookHandler = wh

	logger := bootstrap.NewLogger(0)
	wmLogger := broker.NewSlogAdapter(logger)
	marshaler := broker.RawHeaderMarshaler{}
	rawPub, err := wmnats.NewPublisher(wmnats.PublisherConfig{
		URL:       natsURL,
		Marshaler: marshaler,
		JetStream: wmnats.JetStreamConfig{Disabled: false, AutoProvision: false},
	}, wmLogger)
	if err != nil {
		return nil, err
	}
	env.pub = &tracedPublisher{rec: rec, inner: rawPub}

	rawProvider, err := transfersgw.NewHTTPPaymentProviderClient(env.providerServer.URL, 5*time.Second, nil)
	if err != nil {
		return nil, err
	}
	tracedProvider := &tracedProviderClient{rec: rec, inner: rawProvider}

	paySub, _ := transfersreactors.NewPaymentSubmissionReactor(twPool, tRawStore, tCodec, tracedProvider)
	tracedPaySub, _ := trace.WrapReactor(rec, "transfers", paySub, trace.WithPolicyName("PaymentSubmissionPolicy"))
	guardedPaySub := &paymentGuardReactor{rec: rec, codec: tCodec, raw: paySub, traced: tracedPaySub}
	settledRelay, _ := transfersreactors.NewTransferSettledRelay(tCodec, env.pub)
	tracedSettledRelay, _ := trace.WrapReactor(rec, "transfers", settledRelay, trace.WithReactorAsRelay())
	notifiedRelay, _ := transfersreactors.NewCustomerNotifiedRelay(twPool, tCodec, env.pub)
	tracedNotifiedRelay, _ := trace.WrapReactor(rec, "transfers", notifiedRelay, trace.WithReactorAsRelay())
	reversedRelay, _ := transfersreactors.NewTransferReversedRelay(tCodec, env.pub)
	tracedReversedRelay, _ := trace.WrapReactor(rec, "transfers", reversedRelay, trace.WithReactorAsRelay())
	revNotifiedRelay, _ := transfersreactors.NewCustomerReversalNotifiedRelay(twPool, tCodec, env.pub)
	tracedRevNotifiedRelay, _ := trace.WrapReactor(rec, "transfers", revNotifiedRelay, trace.WithReactorAsRelay())

	tPoison := broker.NewConsumerPoisonHandler(twPool, tDLQ, 3)
	tReg := consumer.NewRegistry()
	_ = tReg.AddReactor(guardedPaySub, consumer.OnStreamTypes(transferspersist.StreamTypeTransfer), consumer.OnEventTypes("TransferInitiated", "TransferApproved"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(tPoison))
	_ = tReg.AddReactor(&tracedOnlyReactor{rec: rec, raw: settledRelay, traced: tracedSettledRelay}, consumer.OnStreamTypes(transferspersist.StreamTypeTransfer), consumer.OnEventTypes("TransferSettled"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(tPoison))
	_ = tReg.AddReactor(&tracedOnlyReactor{rec: rec, raw: notifiedRelay, traced: tracedNotifiedRelay}, consumer.OnStreamTypes(transferspersist.StreamTypeTransfer), consumer.OnEventTypes("TransferPostingConfirmed"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(tPoison))
	_ = tReg.AddReactor(&tracedOnlyReactor{rec: rec, raw: reversedRelay, traced: tracedReversedRelay}, consumer.OnStreamTypes(transferspersist.StreamTypeTransfer), consumer.OnEventTypes("TransferReversed"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(tPoison))
	_ = tReg.AddReactor(&tracedOnlyReactor{rec: rec, raw: revNotifiedRelay, traced: tracedRevNotifiedRelay}, consumer.OnStreamTypes(transferspersist.StreamTypeTransfer), consumer.OnEventTypes("TransferReversalConfirmed"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(tPoison))

	env.transfersDaemon, err = consumer.New(
		twPool, tRawStore, tReg,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(transferspersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(transferspersist.ConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(transferspersist.ConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(transferspersist.ConsumerLeaderLeasesTbl),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithMaxPollInterval(200*time.Millisecond),
		consumer.WithHeartbeatInterval(200*time.Millisecond),
		consumer.WithHeartbeatTimeout(5*time.Second),
		consumer.WithRebalanceInterval(100*time.Millisecond),
	)
	if err != nil {
		return nil, err
	}

	entryRelay, _ := ledgerreactors.NewJournalEntryPostedRelay(env.pub)
	tracedEntryRelay, _ := trace.WrapReactor(rec, "ledger", entryRelay, trace.WithReactorAsRelay())
	entryV2Relay, _ := ledgerreactors.NewJournalEntryPostedV2Relay(env.pub)
	tracedEntryV2Relay, _ := trace.WrapReactor(rec, "ledger", entryV2Relay, trace.WithReactorAsRelay())
	lPoison := broker.NewConsumerPoisonHandler(lwPool, lDLQ, 3)
	lReg := consumer.NewRegistry()
	_ = lReg.AddReactor(&tracedOnlyReactor{rec: rec, raw: entryRelay, traced: tracedEntryRelay}, consumer.OnStreamTypes(ledgerpersist.StreamTypeJournalEntry), consumer.OnEventTypes("JournalEntryPosted"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(lPoison))
	_ = lReg.AddReactor(&tracedOnlyReactor{rec: rec, raw: entryV2Relay, traced: tracedEntryV2Relay}, consumer.OnStreamTypes(ledgerpersist.StreamTypeJournalEntry), consumer.OnEventTypes("JournalEntryPosted"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(lPoison))

	env.ledgerDaemon, err = consumer.New(
		lwPool, lRawStore, lReg,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(ledgerpersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(ledgerpersist.ConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(ledgerpersist.ConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(ledgerpersist.ConsumerLeaderLeasesTbl),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithMaxPollInterval(200*time.Millisecond),
		consumer.WithHeartbeatInterval(200*time.Millisecond),
		consumer.WithHeartbeatTimeout(5*time.Second),
		consumer.WithRebalanceInterval(100*time.Millisecond),
	)
	if err != nil {
		return nil, err
	}

	// Watermill router with traced inbound ACL + policy decorators.
	router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return nil, err
	}
	lSub, _ := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL: natsURL, QueueGroupPrefix: "it_ledger_posting", SubscribersCount: 1,
		CloseTimeout: 3 * time.Second, AckWaitTimeout: 10 * time.Second, SubscribeTimeout: 5 * time.Second,
		Unmarshaler: marshaler,
		JetStream:   wmnats.JetStreamConfig{Disabled: false, AutoProvision: false, DurablePrefix: "it_ledger_posting", SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)}},
	}, wmLogger)
	tSub, _ := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL: natsURL, QueueGroupPrefix: "it_transfers_confirm", SubscribersCount: 1,
		CloseTimeout: 3 * time.Second, AckWaitTimeout: 10 * time.Second, SubscribeTimeout: 5 * time.Second,
		Unmarshaler: marshaler,
		JetStream:   wmnats.JetStreamConfig{Disabled: false, AutoProvision: false, DurablePrefix: "it_transfers_confirm", SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)}},
	}, wmLogger)
	lRevSub, _ := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL: natsURL, QueueGroupPrefix: "it_ledger_rev_posting", SubscribersCount: 1,
		CloseTimeout: 3 * time.Second, AckWaitTimeout: 10 * time.Second, SubscribeTimeout: 5 * time.Second,
		Unmarshaler: marshaler,
		JetStream:   wmnats.JetStreamConfig{Disabled: false, AutoProvision: false, DurablePrefix: "it_ledger_rev_posting", SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)}},
	}, wmLogger)
	tRevSub, _ := wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL: natsURL, QueueGroupPrefix: "it_transfers_rev_confirm", SubscribersCount: 1,
		CloseTimeout: 3 * time.Second, AckWaitTimeout: 10 * time.Second, SubscribeTimeout: 5 * time.Second,
		Unmarshaler: marshaler,
		JetStream:   wmnats.JetStreamConfig{Disabled: false, AutoProvision: false, DurablePrefix: "it_transfers_rev_confirm", SubscribeOptions: []nats.SubOpt{nats.BindStream(broker.StreamName)}},
	}, wmLogger)
	env.subs = []message.Subscriber{lSub, tSub, lRevSub, tRevSub}

	lACL, _ := ledgersubs.NewTransferSettledSubscriber(lCmdBus)
	tACL, _ := transferssubs.NewJournalEntryPostedSubscriber(tCmdBus)
	lRevACL, _ := ledgersubs.NewTransferReversedSubscriber(lCmdBus)
	tRevACL, _ := transferssubs.NewJournalEntryPostedV2Subscriber(tCmdBus)

	retryMW := broker.NewRetryMiddleware(3)
	lh := router.AddConsumerHandler("it_ledger_posting", transferspublic.TopicTransferSettled, lSub, func(msg *message.Message) error { //nolint:contextcheck // Watermill passes context on msg.
		return trace.RunInboundContract(msg.Context(), rec, "ledger", transferspublic.TopicTransferSettled, "TransferSettled Inbound ACL", msg.Metadata, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			polMeta := map[string]string{messaging.MetaTraceID: inSt.TraceID, messaging.MetaEventID: inSt.CurrentStepID}
			return trace.RunPolicy(inCtx, rec, "ledger", "JournalPostingPolicy", polMeta, func(polCtx context.Context) error {
				msg.SetContext(polCtx)
				return lACL.Handle(msg)
			})
		})
	})
	lh.AddMiddleware(broker.NewWatermillDLQMiddleware(lwPool, lDLQ, "it_ledger_posting", transferspublic.TopicTransferSettled, 3), retryMW.Middleware, middleware.Recoverer) //nolint:contextcheck // Watermill middleware extracts context from msg.

	th := router.AddConsumerHandler("it_transfers_confirm", ledgerpublic.TopicJournalEntryPosted, tSub, func(msg *message.Message) error { //nolint:contextcheck // Watermill passes context on msg.
		// Observe the declared `when "linked to transfer"` guard without altering production execution:
		// unlinked manual entries still execute tACL.Handle(msg) directly (which ignores them per Rule 12),
		// while transfer-linked entries trace Inbound ACL -> LedgerConfirmationPolicy -> ConfirmLedgerPosting.
		var peek ledgerpbeventsv1.JournalEntryPosted
		if proto.Unmarshal(msg.Payload, &peek) != nil || peek.GetSourceTransferId() == "" {
			return tACL.Handle(msg)
		}
		return trace.RunInboundContract(msg.Context(), rec, "transfers", ledgerpublic.TopicJournalEntryPosted, "JournalEntryPosted Inbound ACL", msg.Metadata, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			polMeta := map[string]string{messaging.MetaTraceID: inSt.TraceID, messaging.MetaEventID: inSt.CurrentStepID}
			return trace.RunPolicy(inCtx, rec, "transfers", "LedgerConfirmationPolicy", polMeta, func(polCtx context.Context) error {
				msg.SetContext(polCtx)
				return tACL.Handle(msg)
			})
		})
	})
	th.AddMiddleware(broker.NewWatermillDLQMiddleware(twPool, tDLQ, "it_transfers_confirm", ledgerpublic.TopicJournalEntryPosted, 3), retryMW.Middleware, middleware.Recoverer) //nolint:contextcheck // Watermill middleware extracts context from msg.

	lrh := router.AddConsumerHandler("it_ledger_rev_posting", transferspublic.TopicTransferReversed, lRevSub, func(msg *message.Message) error { //nolint:contextcheck // Watermill passes context on msg.
		return trace.RunInboundContract(msg.Context(), rec, "ledger", transferspublic.TopicTransferReversed, "TransferReversed Inbound ACL", msg.Metadata, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			polMeta := map[string]string{messaging.MetaTraceID: inSt.TraceID, messaging.MetaEventID: inSt.CurrentStepID}
			return trace.RunPolicy(inCtx, rec, "ledger", "ReversalPostingPolicy", polMeta, func(polCtx context.Context) error {
				msg.SetContext(polCtx)
				return lRevACL.Handle(msg)
			})
		})
	})
	lrh.AddMiddleware(broker.NewWatermillDLQMiddleware(lwPool, lDLQ, "it_ledger_rev_posting", transferspublic.TopicTransferReversed, 3), retryMW.Middleware, middleware.Recoverer) //nolint:contextcheck // Watermill middleware extracts context from msg.

	trh := router.AddConsumerHandler("it_transfers_rev_confirm", ledgerpublic.TopicJournalEntryPostedV2, tRevSub, func(msg *message.Message) error { //nolint:contextcheck // Watermill passes context on msg.
		var peek ledgerpbeventsv2.JournalEntryPosted
		if proto.Unmarshal(msg.Payload, &peek) != nil || peek.GetEntryType() != "reversal" || peek.GetSourceTransferId() == "" {
			return tRevACL.Handle(msg)
		}
		return trace.RunInboundContract(msg.Context(), rec, "transfers", ledgerpublic.TopicJournalEntryPostedV2, "ReversalPosted Inbound ACL", msg.Metadata, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			polMeta := map[string]string{messaging.MetaTraceID: inSt.TraceID, messaging.MetaEventID: inSt.CurrentStepID}
			return trace.RunPolicy(inCtx, rec, "transfers", "ReversalConfirmationPolicy", polMeta, func(polCtx context.Context) error {
				msg.SetContext(polCtx)
				return tRevACL.Handle(msg)
			})
		})
	})
	trh.AddMiddleware(broker.NewWatermillDLQMiddleware(twPool, tDLQ, "it_transfers_rev_confirm", ledgerpublic.TopicJournalEntryPostedV2, 3), retryMW.Middleware, middleware.Recoverer) //nolint:contextcheck // Watermill middleware extracts context from msg.
	env.router = router

	// Observe customer_notified.v1 on JetStream.
	nc, err := nats.Connect(natsURL)
	if err != nil {
		return nil, err
	}
	env.natsConn = nc
	js, _ := nc.JetStream()
	_, _ = js.Subscribe(transferspublic.TopicCustomerNotified, func(m *nats.Msg) {
		env.notifiedMu.Lock()
		env.notifiedMsgs[m.Header.Get(messaging.MetaEventID)] = append([]byte(nil), m.Data...)
		env.notifiedMu.Unlock()
	}, nats.BindStream(broker.StreamName))
	_, _ = js.Subscribe(transferspublic.TopicCustomerReversalNotified, func(m *nats.Msg) {
		env.reversalNotifiedMu.Lock()
		env.reversalNotifiedMsgs[m.Header.Get(messaging.MetaEventID)] = append([]byte(nil), m.Data...)
		env.reversalNotifiedMu.Unlock()
	}, nats.BindStream(broker.StreamName))

	runCtx, cancel := context.WithCancel(ctx)
	env.cancel = cancel
	g, gCtx := errgroup.WithContext(runCtx)
	env.eg = g
	g.Go(func() error { return env.transfersDaemon.Start(gCtx) })
	g.Go(func() error { return env.ledgerDaemon.Start(gCtx) })
	g.Go(func() error { return env.router.Run(gCtx) })

	readyCtx, readyCancel := context.WithTimeout(ctx, 15*time.Second)
	defer readyCancel()
	if err := env.transfersDaemon.WaitReady(readyCtx); err != nil {
		return nil, fmt.Errorf("transfers daemon ready: %w", err)
	}
	if err := env.ledgerDaemon.WaitReady(readyCtx); err != nil {
		return nil, fmt.Errorf("ledger daemon ready: %w", err)
	}
	select {
	case <-env.router.Running():
	case <-readyCtx.Done():
		return nil, fmt.Errorf("router ready: %w", readyCtx.Err())
	}

	// Touch unused imports guard (ed25519/pgx used by tests).
	var _ ed25519.PublicKey
	var _ pgx.Tx
	return env, nil
}

func (e *testEnv) close() {
	if e.cancel != nil {
		e.cancel()
	}
	_ = e.router.Close()
	if e.eg != nil {
		_ = e.eg.Wait()
	}
	for _, s := range e.subs {
		_ = s.Close()
	}
	if e.pub != nil {
		_ = e.pub.Close()
	}
	if e.natsConn != nil {
		e.natsConn.Close()
	}
	if e.providerServer != nil {
		e.providerServer.Close()
	}
	e.adminPool.Close()
	e.appRWPool.Close()
	e.appROPool.Close()
	e.transfersWorker.Close()
	e.ledgerWorker.Close()
}

func (e *testEnv) sendSignedWebhook(ctx context.Context, body map[string]any) int {
	raw, _ := json.Marshal(body)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	_, _ = mac.Write([]byte(ts))
	_, _ = mac.Write([]byte{'.'})
	_, _ = mac.Write(raw)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, delivery.WebhookPath, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature-Timestamp", ts)
	req.Header.Set("X-Signature", sig)
	rec := httptest.NewRecorder()
	_ = trace.RunInboundExternal(ctx, e.rec, "transfers", "PaymentProvider", func(aclCtx context.Context) error {
		e.webhookHandler.ServeHTTP(rec, req.WithContext(aclCtx))
		return nil
	}, trace.WithInboundACL("PaymentProvider Webhook ACL"))
	return rec.Code
}

func waitUntil(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}
