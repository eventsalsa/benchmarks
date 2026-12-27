//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/dlq"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	auditdomain "github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditpersist "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	auditproj "github.com/example/library-loans/services/backend/internal/component/audit/infra/projections"
	auditsub "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"
	auditqueries "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"

	billingdomain "github.com/example/library-loans/services/backend/internal/component/billing/domain"
	billingcqrs "github.com/example/library-loans/services/backend/internal/component/billing/infra/cqrs"
	billingpersist "github.com/example/library-loans/services/backend/internal/component/billing/infra/persistence"
	billingproj "github.com/example/library-loans/services/backend/internal/component/billing/infra/projections"
	billingsub "github.com/example/library-loans/services/backend/internal/component/billing/infra/subscribers"
	billingcmds "github.com/example/library-loans/services/backend/internal/component/billing/public/commands/v1"
	billingqueries "github.com/example/library-loans/services/backend/internal/component/billing/public/queries/v1"

	catalogdomain "github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogmsg "github.com/example/library-loans/services/backend/internal/component/catalog/infra/messaging"
	catalogpersist "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	catalogproj "github.com/example/library-loans/services/backend/internal/component/catalog/infra/projections"
	catalogsub "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	catalogcmds "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	catalogqueries "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"

	lendingdomain "github.com/example/library-loans/services/backend/internal/component/lending/domain"
	lendingcqrs "github.com/example/library-loans/services/backend/internal/component/lending/infra/cqrs"
	lendingmsg "github.com/example/library-loans/services/backend/internal/component/lending/infra/messaging"
	lendingpersist "github.com/example/library-loans/services/backend/internal/component/lending/infra/persistence"
	lendingproj "github.com/example/library-loans/services/backend/internal/component/lending/infra/projections"
	lendingsub "github.com/example/library-loans/services/backend/internal/component/lending/infra/subscribers"
	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"
	lendingcmds "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
	lendingevents "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	lendingqueries "github.com/example/library-loans/services/backend/internal/component/lending/public/queries/v1"

	patronsdomain "github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patronsmsg "github.com/example/library-loans/services/backend/internal/component/patrons/infra/messaging"
	patronspersist "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	patronsproj "github.com/example/library-loans/services/backend/internal/component/patrons/infra/projections"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	patronscmds "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronsqueries "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"

	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/auth"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

var (
	testPGContainer *tcpostgres.PostgresContainer
	testAdminDSN    string
	testMigratorDSN string
	testRWDSN       string
	testRODSN       string
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve repo root: %v\n", err)
		os.Exit(1)
	}
	rolesSQL := filepath.Join(repoRoot, "infra", "local", "postgres", "roles.sql")
	initRoles := filepath.Join(repoRoot, "infra", "local", "postgres", "init-roles.sh")

	ctr, err := tcpostgres.Run(
		ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("library_loans"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("test-admin-pw"),
		testcontainers.WithEnv(map[string]string{
			"APP_MIGRATOR_PASSWORD": "test-migrator-pw",
			"APP_RW_PASSWORD":       "test-rw-pw",
			"APP_RO_PASSWORD":       "test-ro-pw",
		}),
		testcontainers.WithFiles(
			testcontainers.ContainerFile{HostFilePath: rolesSQL, ContainerFilePath: "/opt/db-init/roles.sql", FileMode: 0o444},
			testcontainers.ContainerFile{HostFilePath: initRoles, ContainerFilePath: "/docker-entrypoint-initdb.d/10-init-roles.sh", FileMode: 0o555},
		),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	testPGContainer = ctr

	host, err := ctr.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "container host: %v\n", err)
		os.Exit(1)
	}
	port, err := ctr.MappedPort(ctx, "5432")
	if err != nil {
		fmt.Fprintf(os.Stderr, "container port: %v\n", err)
		os.Exit(1)
	}
	baseHost := fmt.Sprintf("%s:%s", host, port.Port())
	testAdminDSN = fmt.Sprintf("postgres://postgres:test-admin-pw@%s/library_loans?sslmode=disable", baseHost)
	testMigratorDSN = fmt.Sprintf("postgres://app_migrator:test-migrator-pw@%s/library_loans?sslmode=disable", baseHost)
	testRWDSN = fmt.Sprintf("postgres://app_rw:test-rw-pw@%s/library_loans?sslmode=disable", baseHost)
	testRODSN = fmt.Sprintf("postgres://app_ro:test-ro-pw@%s/library_loans?sslmode=disable", baseHost)

	if err := bootstrap.RunMigrations(ctx, testMigratorDSN); err != nil {
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		_ = testPGContainer.Terminate(ctx)
		os.Exit(1)
	}

	code := m.Run()
	_ = testPGContainer.Terminate(ctx)
	os.Exit(code)
}

func resolveBC(cmd any) string {
	switch cmd.(type) {
	case *patronscmds.RegisterPatron, *patronscmds.UpdatePatronContact,
		*patronscmds.SuspendPatron, *patronscmds.ReinstatePatron, *patronscmds.ErasePatron:
		return "patrons"
	case *catalogcmds.AddBook, *catalogcmds.UpdateBook, *catalogcmds.AddCopy,
		*catalogcmds.ReleaseQuarantine, *catalogcmds.RetireCopy,
		catalogdomain.MarkCopyCheckedOut, catalogdomain.RestockCopy, catalogdomain.QuarantineCopy:
		return "catalog"
	case *lendingcmds.CheckoutCopy, *lendingcmds.ReturnCopy,
		lendingdomain.RegisterPatronStanding, lendingdomain.SuspendPatronStanding,
		lendingdomain.ReinstatePatronStanding, lendingdomain.ClosePatronStanding,
		lendingdomain.RegisterAvailableCopy, lendingdomain.MarkCopyAvailable, lendingdomain.MarkCopyUnavailable:
		return "lending"
	case *billingcmds.PayFine, *billingcmds.WaiveFine, billingdomain.AssessLateFee:
		return "billing"
	case auditdomain.RecordLoanReturnAudit:
		return "audit"
	default:
		return ""
	}
}

func commandName(cmd any) string {
	switch cmd.(type) {
	case *patronscmds.RegisterPatron:
		return "RegisterPatron"
	case *patronscmds.UpdatePatronContact:
		return "UpdatePatronContact"
	case *patronscmds.SuspendPatron:
		return "SuspendPatron"
	case *patronscmds.ReinstatePatron:
		return "ReinstatePatron"
	case *patronscmds.ErasePatron:
		return "ErasePatron"
	case *catalogcmds.AddBook:
		return "AddBook"
	case *catalogcmds.UpdateBook:
		return "UpdateBook"
	case *catalogcmds.AddCopy:
		return "AddCopy"
	case *catalogcmds.ReleaseQuarantine:
		return "ReleaseQuarantine"
	case *catalogcmds.RetireCopy:
		return "RetireCopy"
	case catalogdomain.MarkCopyCheckedOut:
		return "MarkCopyCheckedOut"
	case catalogdomain.RestockCopy:
		return "RestockCopy"
	case catalogdomain.QuarantineCopy:
		return "QuarantineCopy"
	case *lendingcmds.CheckoutCopy:
		return "CheckoutCopy"
	case *lendingcmds.ReturnCopy:
		return "ReturnCopy"
	case lendingdomain.RegisterPatronStanding:
		return "RegisterPatronStanding"
	case lendingdomain.SuspendPatronStanding:
		return "SuspendPatronStanding"
	case lendingdomain.ReinstatePatronStanding:
		return "ReinstatePatronStanding"
	case lendingdomain.ClosePatronStanding:
		return "ClosePatronStanding"
	case lendingdomain.RegisterAvailableCopy:
		return "RegisterAvailableCopy"
	case lendingdomain.MarkCopyAvailable:
		return "MarkCopyAvailable"
	case lendingdomain.MarkCopyUnavailable:
		return "MarkCopyUnavailable"
	case *billingcmds.PayFine:
		return "PayFine"
	case *billingcmds.WaiveFine:
		return "WaiveFine"
	case billingdomain.AssessLateFee:
		return "AssessLateFee"
	case auditdomain.RecordLoanReturnAudit:
		return "RecordLoanReturnAudit"
	default:
		return ""
	}
}

type pendingOutbound struct {
	ctx     context.Context
	aclName string
}

type tracingEnv struct {
	rec       *choreo.Recorder
	admin     *pgxpool.Pool
	rwPool    *pgxpool.Pool
	roPool    *pgxpool.Pool
	dbs       bootstrap.ScopedDBs
	crypto    patronspersist.CryptoDeps
	cmdBus    *command.Bus
	queryBus  *query.Bus
	logBuf    *bytes.Buffer
	wmLogger  watermill.LoggerAdapter
	dlqStore  *bootstrapDLQ
	evPending map[string][]pendingOutbound
}

type tracingOutboxWriter struct {
	inner     func(context.Context, pgx.Tx, string, []any) error
	eventName func(any) string
	topicOf   func(any) string
	aclOf     func(any) string
	pending   map[string][]pendingOutbound
}

type tracingVersionedOutboxWriter struct {
	inner     func(context.Context, pgx.Tx, string, int64, []any) error
	eventName func(any) string
	topicOf   func(any) string
	aclOf     func(any) string
	pending   map[string][]pendingOutbound
}

func (w tracingVersionedOutboxWriter) Write(ctx context.Context, tx pgx.Tx, id string, sourceVersion int64, emitted []any) error {
	if err := w.inner(ctx, tx, id, sourceVersion, emitted); err != nil {
		return err
	}
	queuePendingOutbox(ctx, w.pending, w.eventName, w.topicOf, w.aclOf, emitted)
	return nil
}

func (w tracingOutboxWriter) Write(ctx context.Context, tx pgx.Tx, id string, emitted []any) error {
	if err := w.inner(ctx, tx, id, emitted); err != nil {
		return err
	}
	queuePendingOutbox(ctx, w.pending, w.eventName, w.topicOf, w.aclOf, emitted)
	return nil
}

func queuePendingOutbox(
	ctx context.Context,
	pending map[string][]pendingOutbound,
	eventName func(any) string,
	topicOf func(any) string,
	aclOf func(any) string,
	emitted []any,
) {
	if pending == nil {
		return
	}
	for _, ev := range emitted {
		topic := topicOf(ev)
		if topic == "" {
			continue
		}
		evName := eventName(ev)
		evCtx, ok := trace.StateEventContext(ctx, evName)
		hopCtx := context.Background()
		if ok {
			if st, hasSt := choreo.TraceStateFromContext(evCtx); hasSt {
				hopCtx = choreo.WithTraceState(hopCtx, st)
			}
		}
		aclName := ""
		if aclOf != nil {
			aclName = aclOf(ev)
		}
		pending[topic] = append(pending[topic], pendingOutbound{ctx: hopCtx, aclName: aclName})
	}
}

func (e *tracingEnv) popEventCtx(fallback context.Context, topic, defaultACL string) (context.Context, string) {
	if e.evPending == nil {
		return fallback, defaultACL
	}
	q := e.evPending[topic]
	if len(q) == 0 {
		return fallback, defaultACL
	}
	p := q[0]
	e.evPending[topic] = q[1:]
	if p.aclName != "" {
		defaultACL = p.aclName
	}
	return p.ctx, defaultACL
}

type bootstrapDLQ struct {
	patrons *schemaiso.RoleScopedPool
}

type outboxMsg struct {
	topic   string
	uuid    string
	payload []byte
	meta    map[string]string
}

func readOutbox(ctx context.Context, admin *pgxpool.Pool, table string, afterOffset int64) ([]outboxMsg, int64, error) {
	rows, err := admin.Query(ctx, fmt.Sprintf(`
		SELECT "offset", payload, metadata
		FROM %s
		WHERE "offset" > $1
		ORDER BY "offset" ASC
	`, table), afterOffset)
	if err != nil {
		return nil, afterOffset, err
	}
	defer rows.Close()

	var msgs []outboxMsg
	maxOff := afterOffset
	for rows.Next() {
		var off int64
		var rawPayload []byte
		var rawMeta []byte
		if err := rows.Scan(&off, &rawPayload, &rawMeta); err != nil {
			return nil, maxOff, err
		}
		// Watermill forwarder wraps the inner message JSON in payload.
		var outer struct {
			UUID     string            `json:"uuid"`
			Payload  string            `json:"payload"`
			Metadata map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(rawPayload, &outer); err != nil {
			return nil, maxOff, fmt.Errorf("decode forwarder envelope: %w", err)
		}
		innerPayload, err := base64.StdEncoding.DecodeString(outer.Payload)
		if err != nil {
			return nil, maxOff, fmt.Errorf("decode inner payload: %w", err)
		}
		var outerMeta map[string]string
		_ = json.Unmarshal(rawMeta, &outerMeta)
		topic := outerMeta["_watermill_forwarder_destination_topic"]
		if topic == "" {
			topic = outer.Metadata[cqrsmsg.MetaType]
		}
		msgs = append(msgs, outboxMsg{
			topic:   topic,
			uuid:    outer.UUID,
			payload: innerPayload,
			meta:    outer.Metadata,
		})
		if off > maxOff {
			maxOff = off
		}
	}
	return msgs, maxOff, rows.Err()
}

func setupEnv(t *testing.T, withTracing bool) *tracingEnv {
	t.Helper()
	ctx := context.Background()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	wmLogger := msgkit.NewWatermillSlogLogger(logger)

	opts := bootstrap.PoolOptions{MaxConns: 16, MinConns: 2, IdleTxTimeout: 30 * time.Second}
	admin, err := bootstrap.NewPool(ctx, testAdminDSN, opts)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	rwPool, err := bootstrap.NewPool(ctx, testRWDSN, opts)
	if err != nil {
		t.Fatalf("rw pool: %v", err)
	}
	roPool, err := bootstrap.NewPool(ctx, testRODSN, opts)
	if err != nil {
		t.Fatalf("ro pool: %v", err)
	}
	t.Cleanup(func() {
		roPool.Close()
		rwPool.Close()
		admin.Close()
	})

	dbs, err := bootstrap.NewScopedDBs(bootstrap.PoolSet{RW: rwPool, RO: roPool})
	if err != nil {
		t.Fatalf("scoped dbs: %v", err)
	}

	kek := bytes.Repeat([]byte{0x42}, 32)
	crypto, err := bootstrap.NewPatronsCrypto(config.Config{
		KEKCurrentID:     "k1",
		KEKRing:          map[string][]byte{"k1": kek},
		KEKCacheTTL:      30 * time.Second,
		BlindIndexSecret: config.Secret("integration-test-blind-index-secret-32b"),
	})
	if err != nil {
		t.Fatalf("patrons crypto: %v", err)
	}

	var rec *choreo.Recorder
	var innerMws []command.Middleware
	if withTracing {
		rec, err = choreo.NewRecorder()
		if err != nil {
			t.Fatalf("new recorder: %v", err)
		}
		routedMW, err := trace.RoutedCommandMiddleware(
			rec,
			resolveBC,
			trace.WithCommandNamer(commandName),
			trace.WithActorExtractor(auth.ActorFromContext),
		)
		if err != nil {
			t.Fatalf("routed cmd middleware: %v", err)
		}
		innerMws = append(innerMws, routedMW)
	}

	patronsDLQ, err := bootstrap.NewDLQStore("patrons")
	if err != nil {
		t.Fatalf("patrons dlq: %v", err)
	}

	evPending := make(map[string][]pendingOutbound)
	patronsOutboxReal := patronsmsg.OutboxWriter{Logger: wmLogger}
	catalogOutboxReal := catalogmsg.OutboxWriter{Logger: wmLogger}
	lendingOutboxReal := lendingmsg.OutboxWriter{Logger: wmLogger}

	var patronsOutbox patronspersist.OutboxWriter = patronsOutboxReal
	var catalogOutbox catalogpersist.OutboxWriter = catalogOutboxReal
	var lendingOutbox lendingpersist.OutboxWriter = lendingOutboxReal
	if withTracing {
		patronsOutbox = tracingVersionedOutboxWriter{
			inner:     patronsOutboxReal.Write,
			eventName: patronsdomain.EventName,
			topicOf: func(ev any) string {
				switch patronsdomain.EventName(ev) {
				case "PatronRegistered":
					return patronspub.TopicPatronRegisteredV1
				case "PatronSuspended":
					return patronspub.TopicPatronSuspendedV1
				case "PatronReinstated":
					return patronspub.TopicPatronReinstatedV1
				case "PatronErased":
					return patronspub.TopicPatronErasedV1
				default:
					return ""
				}
			},
			aclOf: func(ev any) string {
				return patronsdomain.EventName(ev) + " Outbound ACL"
			},
			pending: evPending,
		}
		catalogOutbox = tracingVersionedOutboxWriter{
			inner:     catalogOutboxReal.Write,
			eventName: catalogdomain.EventName,
			topicOf: func(ev any) string {
				switch catalogdomain.EventName(ev) {
				case "CopyAdded":
					return catalogpub.TopicCopyAddedV1
				case "CopyRestocked", "CopyQuarantineReleased":
					return catalogpub.TopicCopyRestockedV1
				case "CopyQuarantined":
					return catalogpub.TopicCopyQuarantinedV1
				case "CopyRetired":
					return catalogpub.TopicCopyRetiredV1
				default:
					return ""
				}
			},
			aclOf: func(ev any) string {
				return catalogdomain.EventName(ev) + " Outbound ACL"
			},
			pending: evPending,
		}
		lendingOutbox = tracingOutboxWriter{
			inner:     lendingOutboxReal.Write,
			eventName: lendingdomain.EventName,
			topicOf: func(ev any) string {
				switch lendingdomain.EventName(ev) {
				case "LoanCheckedOut":
					return lendingpub.TopicLoanCheckedOutV1
				case "LoanReturned":
					return lendingpub.TopicLoanReturnedV1
				default:
					return ""
				}
			},
			aclOf: func(ev any) string {
				return lendingdomain.EventName(ev) + " Outbound ACL"
			},
			pending: evPending,
		}
	}

	patronsAdapter := patronspersist.NewPatronAdapter(patronspersist.PatronAdapterDeps{
		DB:     dbs.PatronsRW,
		Crypto: crypto,
		Inline: patronsproj.PatronSummaryProjector{},
		Outbox: patronsOutbox,
		OnErased: postEraseHookFunc(func(c context.Context, pid string) error {
			return schemaiso.InTx(c, dbs.PatronsRW, func(txCtx context.Context, tx pgx.Tx) error {
				_, err := patronsDLQ.ScrubBySubject(txCtx, tx, pid)
				return err
			})
		}),
	})
	catProj := catalogproj.CatalogProjector{}
	booksAdapter := catalogpersist.NewBookAdapter(dbs.CatalogRW, catProj)
	copyStore := catalogpersist.NewCopyStore(dbs.CatalogRW, catProj, catalogOutbox)
	copiesAdapter := copyStore.Adapter()
	var copyFence catalogcqrs.LoanFencedCopyApplier = copyStore
	loansAdapter := lendingpersist.NewLoanAdapter(dbs.LendingRW, lendingproj.PatronLoansProjector{}, lendingOutbox)
	standingStore := lendingpersist.NewStandingStore(dbs.LendingRW)
	availStore := lendingpersist.NewAvailabilityStore(dbs.LendingRW)
	standingsAdapter := standingStore.Adapter()
	availAdapter := availStore.Adapter()
	var syncStandings lendingcqrs.StandingSyncApplier = standingStore
	var syncAvail lendingcqrs.AvailabilitySyncApplier = availStore
	finesAdapter := billingpersist.NewFineAdapter(dbs.BillingRW, billingproj.PatronFinesProjector{})
	auditAdapter := auditpersist.NewAuditEntryAdapter(dbs.AuditRW, auditproj.ReturnAuditLogProjector{})

	if withTracing {
		copyFence = tracingLoanFence{
			rec:   rec,
			inner: copyStore,
			out:   evPending,
		}
		syncStandings = tracingStandingSync{rec: rec, inner: standingStore}
		syncAvail = tracingAvailSync{rec: rec, inner: availStore}
	}

	if withTracing {
		evVer := trace.WithStateEventMetadata(func(_ string, _ any) map[string]any {
			return map[string]any{"eventVersion": 1}
		})
		patronsAdapter, err = trace.WrapStateAdapter(rec, "patrons", patronsAdapter,
			evVer,
			trace.WithStateEventNamer(patronsdomain.EventName),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_summaries", ReadModel: "patrons.patron_summaries", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"patronID": id}}}
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		booksAdapter, err = trace.WrapStateAdapter(rec, "catalog", booksAdapter,
			evVer,
			trace.WithStateEventNamer(catalogdomain.EventName),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "book_catalog", ReadModel: "catalog.book_catalog", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"bookID": id}}}
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		copiesAdapter, err = trace.WrapStateAdapter(rec, "catalog", copiesAdapter,
			evVer,
			trace.WithStateEventNamer(catalogdomain.EventName),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "copy_inventory", ReadModel: "catalog.copy_inventory", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"copyID": id}}}
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		loansAdapter, err = trace.WrapStateAdapter(rec, "lending", loansAdapter,
			evVer,
			trace.WithStateEventNamer(lendingdomain.EventName),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_loans", ReadModel: "lending.patron_loans", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"loanID": id}}}
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		standingsAdapter, err = trace.WrapStateAdapter(rec, "lending", standingsAdapter, evVer, trace.WithStateEventNamer(lendingdomain.EventName))
		if err != nil {
			t.Fatal(err)
		}
		availAdapter, err = trace.WrapStateAdapter(rec, "lending", availAdapter, evVer, trace.WithStateEventNamer(lendingdomain.EventName))
		if err != nil {
			t.Fatal(err)
		}
		finesAdapter, err = trace.WrapStateAdapter(rec, "billing", finesAdapter,
			evVer,
			trace.WithStateEventNamer(billingdomain.EventName),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_fines", ReadModel: "billing.patron_fines", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"fineID": id}}}
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		auditAdapter, err = trace.WrapStateAdapter(rec, "audit", auditAdapter,
			evVer,
			trace.WithStateEventNamer(auditdomain.EventName),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "return_audit_log", ReadModel: "audit.return_audit_log", Operation: "insert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"auditID": id}}}
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	cmdBus, err := bootstrap.NewCommandBus(bootstrap.ClassifyAllErrors, bootstrap.IsRetryableCommandError, innerMws...)
	if err != nil {
		t.Fatal(err)
	}
	if err := patronscqrs.RegisterCommands(cmdBus, patronsAdapter); err != nil {
		t.Fatal(err)
	}
	if err := catalogcqrs.RegisterCommands(cmdBus, booksAdapter, copiesAdapter, copyFence); err != nil {
		t.Fatal(err)
	}
	if err := lendingcqrs.RegisterCommands(cmdBus, loansAdapter, standingsAdapter, availAdapter, lendingcqrs.SyncAppliers{
		Standings:    syncStandings,
		Availability: syncAvail,
	}); err != nil {
		t.Fatal(err)
	}
	if err := billingcqrs.RegisterCommands(cmdBus, finesAdapter); err != nil {
		t.Fatal(err)
	}
	if err := auditcqrs.RegisterCommands(cmdBus, auditAdapter); err != nil {
		t.Fatal(err)
	}

	queryBus, err := bootstrap.NewQueryBus()
	if err != nil {
		t.Fatal(err)
	}
	if err := bootstrap.RegisterAllQueries(queryBus, dbs, crypto); err != nil {
		t.Fatal(err)
	}

	return &tracingEnv{
		rec:       rec,
		admin:     admin,
		rwPool:    rwPool,
		roPool:    roPool,
		dbs:       dbs,
		crypto:    crypto,
		cmdBus:    cmdBus,
		queryBus:  queryBus,
		logBuf:    &logBuf,
		wmLogger:  wmLogger,
		dlqStore:  &bootstrapDLQ{patrons: dbs.PatronsRW},
		evPending: evPending,
	}
}

type postEraseHookFunc func(context.Context, string) error

func (f postEraseHookFunc) OnErased(ctx context.Context, pid string) error { return f(ctx, pid) }

func libCtx(ctx context.Context, flowKey string) context.Context {
	ctx = auth.WithClaims(ctx, auth.Claims{Subject: "librarian-1", Roles: []string{auth.RoleLibrarian}})
	if flowKey != "" {
		ctx = choreo.WithFlowKey(ctx, flowKey)
	}
	return ctx
}

// relayOutboxMessage dispatches an outbox message through real inbound ACL subscriber handlers
// wrapped in canonical eventsalsa-choreo-trace helpers.
func relayOutboxMessage(ctx context.Context, t *testing.T, e *tracingEnv, m outboxMsg) {
	t.Helper()
	makeMsg := func(c context.Context, meta map[string]string) *message.Message {
		wm := message.NewMessage(m.uuid, m.payload)
		for k, v := range meta {
			wm.Metadata.Set(k, v)
		}
		wm.SetContext(c)
		return wm
	}

	lendingPatronsH := lendingsub.PatronsEventsHandler{Bus: e.cmdBus}
	lendingCatalogH := lendingsub.CatalogEventsHandler{Bus: e.cmdBus}
	catalogLendingH := catalogsub.LendingEventsHandler{Bus: e.cmdBus}
	billingLendingH := billingsub.LendingEventsHandler{Bus: e.cmdBus}
	auditLendingH := auditsub.LendingEventsHandler{Bus: e.cmdBus}

	runConsumer := func(consumerBC, inACL, policyName, whenCondition string, fn func(*message.Message) error) {
		outMeta := make(map[string]string, len(m.meta))
		for k, v := range m.meta {
			outMeta[k] = v
		}
		if e.rec == nil {
			if err := fn(makeMsg(ctx, outMeta)); err != nil {
				t.Fatalf("consumer %s (%s) failed: %v", consumerBC, policyName, err)
			}
			return
		}
		err := trace.RunInboundContract(ctx, e.rec, consumerBC, m.topic, inACL, outMeta, func(inCtx context.Context) error {
			inSt, ok := choreo.TraceStateFromContext(inCtx)
			if !ok {
				return errors.New("missing inbound ACL trace state")
			}
			policyMeta := map[string]string{
				cqrsmsg.MetaTraceID: inSt.TraceID,
				cqrsmsg.MetaEventID: inSt.CurrentStepID,
			}
			if whenCondition != "" {
				policyMeta["condition"] = whenCondition
			}
			return trace.RunPolicy(inCtx, e.rec, consumerBC, policyName, policyMeta, func(polCtx context.Context) error {
				polSt, _ := choreo.TraceStateFromContext(polCtx)
				msgMeta := make(map[string]string, len(outMeta))
				for k, v := range outMeta {
					msgMeta[k] = v
				}
				msgMeta[cqrsmsg.MetaTraceID] = polSt.TraceID
				msgMeta[cqrsmsg.MetaEventID] = polSt.CurrentStepID
				return fn(makeMsg(polCtx, msgMeta))
			})
		})
		if err != nil {
			t.Fatalf("traced consumer %s (%s) failed: %v", consumerBC, policyName, err)
		}
	}

	dispatchOut := func(producerBC, outACL string, fn func(context.Context)) {
		parentCtx, resolvedACL := e.popEventCtx(ctx, m.topic, outACL)
		if e.rec == nil {
			fn(parentCtx)
			return
		}
		err := trace.RunOutboundContract(parentCtx, e.rec, producerBC, m.topic, resolvedACL, func(ieCtx context.Context) error {
			if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
				m.meta[cqrsmsg.MetaTraceID] = st.TraceID
				m.meta[cqrsmsg.MetaEventID] = st.CurrentStepID
			}
			fn(ieCtx)
			return nil
		})
		if err != nil {
			t.Fatalf("outbound contract %s: %v", m.topic, err)
		}
	}

	switch m.topic {
	case patronspub.TopicPatronRegisteredV1:
		dispatchOut("patrons", "PatronRegistered Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "PatronRegistered Lending Inbound ACL", "PatronSyncPolicy", "", lendingPatronsH.HandlePatronRegistered)
		})
	case patronspub.TopicPatronSuspendedV1:
		dispatchOut("patrons", "PatronSuspended Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "PatronSuspended Lending Inbound ACL", "PatronSyncPolicy", "", lendingPatronsH.HandlePatronSuspended)
		})
	case patronspub.TopicPatronReinstatedV1:
		dispatchOut("patrons", "PatronReinstated Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "PatronReinstated Lending Inbound ACL", "PatronSyncPolicy", "", lendingPatronsH.HandlePatronReinstated)
		})
	case patronspub.TopicPatronErasedV1:
		dispatchOut("patrons", "PatronErased Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "PatronErased Lending Inbound ACL", "PatronSyncPolicy", "", lendingPatronsH.HandlePatronErased)
		})
	case catalogpub.TopicCopyAddedV1:
		dispatchOut("catalog", "CopyAdded Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "CopyAdded Lending Inbound ACL", "CopySyncPolicy", "", lendingCatalogH.HandleCopyAdded)
		})
	case catalogpub.TopicCopyRestockedV1:
		dispatchOut("catalog", "CopyRestocked Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "CopyRestocked Lending Inbound ACL", "CopySyncPolicy", "", lendingCatalogH.HandleCopyRestocked)
		})
	case catalogpub.TopicCopyQuarantinedV1:
		dispatchOut("catalog", "CopyQuarantined Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "CopyQuarantined Lending Inbound ACL", "CopySyncPolicy", "", lendingCatalogH.HandleCopyQuarantined)
		})
	case catalogpub.TopicCopyRetiredV1:
		dispatchOut("catalog", "CopyRetired Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("lending", "CopyRetired Lending Inbound ACL", "CopySyncPolicy", "", lendingCatalogH.HandleCopyRetired)
		})
	case lendingpub.TopicLoanCheckedOutV1:
		dispatchOut("lending", "LoanCheckedOut Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("catalog", "LoanCheckedOut Catalog Inbound ACL", "CopyCheckoutSyncPolicy", "", catalogLendingH.HandleLoanCheckedOut)
		})
	case lendingpub.TopicLoanReturnedV1:
		var pb lendingevents.LoanReturned
		_ = proto.Unmarshal(m.payload, &pb)
		dispatchOut("lending", "LoanReturned Outbound ACL", func(ieCtx context.Context) {
			ctx = ieCtx
			runConsumer("audit", "LoanReturned Audit Inbound ACL", "LoanReturnAuditPolicy", "", auditLendingH.HandleLoanReturned)
			runConsumer("catalog", "LoanReturned Catalog Inbound ACL", "CopyReturnPolicy", "", catalogLendingH.HandleLoanReturned)
			if pb.GetOverdueDays() > 0 {
				runConsumer("billing", "LoanReturned Billing Inbound ACL", "LateFeePolicy", "", billingLendingH.HandleLoanReturned)
			} else {
				// Still execute the real billing subscriber handler (must be a clean no-op when on-time),
				// without emitting an overdue policy boundary span.
				if err := billingLendingH.HandleLoanReturned(makeMsg(context.Background(), m.meta)); err != nil {
					t.Fatalf("on-time billing handler failed: %v", err)
				}
			}
		})
	}
}

func drainAllOutboxes(ctx context.Context, t *testing.T, e *tracingEnv, pOff, cOff, lOff *int64) {
	t.Helper()
	for range 10 {
		progressed := false
		for _, item := range []struct {
			table string
			off   *int64
		}{
			{patronsmsg.OutboxMessagesTable, pOff},
			{catalogmsg.OutboxMessagesTable, cOff},
			{lendingmsg.OutboxMessagesTable, lOff},
		} {
			msgs, nextOff, err := readOutbox(ctx, e.admin, item.table, *item.off)
			if err != nil {
				t.Fatalf("read outbox %s: %v", item.table, err)
			}
			*item.off = nextOff
			for _, m := range msgs {
				progressed = true
				relayOutboxMessage(ctx, t, e, m)
			}
		}
		if !progressed {
			return
		}
	}
}

func TestChoreoScenarios(t *testing.T) {
	e := setupEnv(t, true)
	seedEnv := setupEnv(t, false)
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	var pOff, cOff, lOff int64

	// Helper to set up an active patron, book, and copy via an untraced real adapter instance
	// so fixture setup does not pollute CHOREO_TRACE_OUT with empty flowKey traces.
	seedReady := func(suffix string) (patronID, bookID, copyID string) {
		patronID = uuid.NewString()
		bookID = uuid.NewString()
		copyID = uuid.NewString()
		baseCtx := libCtx(ctx, "")
		if err := seedEnv.cmdBus.Dispatch(baseCtx, &patronscmds.RegisterPatron{
			PatronId: patronID, MembershipNumber: "SEED-" + suffix, FullName: "Seed Patron",
			Email: "seed-" + suffix + "@example.org", Phone: "555-0001", Address: "1 Seed Ln",
			RegisteredAt: timestamppb.New(now),
		}); err != nil {
			t.Fatalf("seed patron: %v", err)
		}
		if err := seedEnv.cmdBus.Dispatch(baseCtx, &catalogcmds.AddBook{
			BookId: bookID, Isbn: "978-SEED-" + suffix, Title: "Seed Book", Author: "Author",
			PublishedYear: 2024, AddedAt: timestamppb.New(now),
		}); err != nil {
			t.Fatalf("seed book: %v", err)
		}
		if err := seedEnv.cmdBus.Dispatch(baseCtx, &catalogcmds.AddCopy{
			CopyId: copyID, BookId: bookID, Barcode: "BC-SEED-" + suffix, AddedAt: timestamppb.New(now),
		}); err != nil {
			t.Fatalf("seed copy: %v", err)
		}
		drainAllOutboxes(baseCtx, t, seedEnv, &pOff, &cOff, &lOff)
		return patronID, bookID, copyID
	}

	// 1. patrons: patron-lifecycle
	p1 := uuid.NewString()
	sCtx := libCtx(ctx, "patron-lifecycle")
	mustDispatch(t, e, sCtx, &patronscmds.RegisterPatron{
		PatronId: p1, MembershipNumber: "MEM-LIFE-1", FullName: "Ada Lovelace",
		Email: "ada-life@example.org", Phone: "555-1001", Address: "10 Engine Way",
		RegisteredAt: timestamppb.New(now),
	})
	drainAllOutboxes(sCtx, t, e, &pOff, &cOff, &lOff)
	mustDispatch(t, e, sCtx, &patronscmds.UpdatePatronContact{
		PatronId: p1, Email: "ada-life-2@example.org", Phone: "555-1002", Address: "11 Engine Way",
		UpdatedAt: timestamppb.New(now.Add(time.Minute)),
	})
	mustDispatch(t, e, sCtx, &patronscmds.SuspendPatron{PatronId: p1, Reason: "overdue", SuspendedAt: timestamppb.New(now.Add(2 * time.Minute))})
	drainAllOutboxes(sCtx, t, e, &pOff, &cOff, &lOff)
	mustDispatch(t, e, sCtx, &patronscmds.ReinstatePatron{PatronId: p1, ReinstatedAt: timestamppb.New(now.Add(3 * time.Minute))})
	drainAllOutboxes(sCtx, t, e, &pOff, &cOff, &lOff)
	mustDispatch(t, e, sCtx, &patronscmds.ErasePatron{PatronId: p1, ErasedAt: timestamppb.New(now.Add(4 * time.Minute))})
	drainAllOutboxes(sCtx, t, e, &pOff, &cOff, &lOff)

	// 2. patrons: duplicate-patron-rejected
	dupCtx := libCtx(ctx, "duplicate-patron-rejected")
	dupP := uuid.NewString()
	mustDispatch(t, seedEnv, libCtx(ctx, ""), &patronscmds.RegisterPatron{
		PatronId: dupP, MembershipNumber: "MEM-DUP-1", FullName: "Dup",
		Email: "dup@example.org", Phone: "555-2001", Address: "2 Dup St", RegisteredAt: timestamppb.New(now),
	})
	drainAllOutboxes(libCtx(ctx, ""), t, seedEnv, &pOff, &cOff, &lOff)
	if err := e.cmdBus.Dispatch(dupCtx, &patronscmds.RegisterPatron{
		PatronId: uuid.NewString(), MembershipNumber: "MEM-DUP-1", FullName: "Dup2",
		Email: "dup2@example.org", Phone: "555-2002", Address: "3 Dup St", RegisteredAt: timestamppb.New(now),
	}); !command.IsRejected(err) {
		t.Fatalf("expected duplicate patron rejected, got %v", err)
	}

	// 3. patrons: update-erased-patron-rejected
	if err := e.cmdBus.Dispatch(libCtx(ctx, "update-erased-patron-rejected"), &patronscmds.UpdatePatronContact{
		PatronId: p1, Email: "nope@example.org", Phone: "555-0000", Address: "Nowhere", UpdatedAt: timestamppb.New(now.Add(5 * time.Minute)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected update erased patron rejected, got %v", err)
	}

	// 4. catalog: catalog-book-and-copy-lifecycle
	catCtx := libCtx(ctx, "catalog-book-and-copy-lifecycle")
	b1, c1 := uuid.NewString(), uuid.NewString()
	mustDispatch(t, e, catCtx, &catalogcmds.AddBook{BookId: b1, Isbn: "978-LIFE-1", Title: "DDIA", Author: "Kleppmann", PublishedYear: 2017, AddedAt: timestamppb.New(now)})
	mustDispatch(t, e, catCtx, &catalogcmds.UpdateBook{BookId: b1, Title: "DDIA 2e", Author: "Kleppmann", PublishedYear: 2026, UpdatedAt: timestamppb.New(now.Add(time.Minute))})
	mustDispatch(t, e, catCtx, &catalogcmds.AddCopy{CopyId: c1, BookId: b1, Barcode: "BC-LIFE-1", AddedAt: timestamppb.New(now)})
	drainAllOutboxes(catCtx, t, e, &pOff, &cOff, &lOff)
	mustDispatch(t, e, catCtx, &catalogcmds.RetireCopy{CopyId: c1, Reason: "worn out", RetiredAt: timestamppb.New(now.Add(2 * time.Minute))})
	drainAllOutboxes(catCtx, t, e, &pOff, &cOff, &lOff)

	// 5. catalog: duplicate-isbn-rejected & duplicate-barcode-rejected
	if err := e.cmdBus.Dispatch(libCtx(ctx, "duplicate-isbn-rejected"), &catalogcmds.AddBook{
		BookId: uuid.NewString(), Isbn: "978-LIFE-1", Title: "Dup", Author: "X", PublishedYear: 2020, AddedAt: timestamppb.New(now),
	}); !command.IsRejected(err) {
		t.Fatalf("expected duplicate isbn rejected, got %v", err)
	}
	if err := e.cmdBus.Dispatch(libCtx(ctx, "duplicate-barcode-rejected"), &catalogcmds.AddCopy{
		CopyId: uuid.NewString(), BookId: b1, Barcode: "BC-LIFE-1", AddedAt: timestamppb.New(now),
	}); !command.IsRejected(err) {
		t.Fatalf("expected duplicate barcode rejected, got %v", err)
	}

	// 6. journeys + release-quarantined-copy + billing + audit
	runReturnJourney := func(slug, suffix, condition string, overdueDays int64) (loanID, copyID, patronID string) {
		patronID, _, copyID = seedReady(suffix)
		loanID = uuid.NewString()
		dueAt := now.Add(14 * 24 * time.Hour)
		retAt := dueAt.Add(-time.Hour)
		if overdueDays > 0 {
			retAt = dueAt.Add(time.Duration(overdueDays) * 24 * time.Hour)
		}
		base := libCtx(ctx, "")
		mustDispatch(t, seedEnv, base, &lendingcmds.CheckoutCopy{
			LoanId: loanID, PatronId: patronID, CopyId: copyID,
			CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(dueAt),
		})
		drainAllOutboxes(base, t, seedEnv, &pOff, &cOff, &lOff)

		jCtx := libCtx(ctx, slug)
		mustDispatch(t, e, jCtx, &lendingcmds.ReturnCopy{
			LoanId: loanID, Condition: condition, Notes: "journey " + slug, ReturnedAt: timestamppb.New(retAt),
		})
		drainAllOutboxes(jCtx, t, e, &pOff, &cOff, &lOff)
		return loanID, copyID, patronID
	}

	runReturnJourney("return-intact-on-time", "j1", "intact", 0)
	_, dmgCopyID, _ := runReturnJourney("return-damaged-on-time", "j2", "damaged", 0)
	ovLoanID, _, _ := runReturnJourney("return-intact-overdue", "j3", "intact", 3)
	bothLoanID, _, _ := runReturnJourney("return-damaged-and-overdue", "j4", "damaged", 2)
	runReturnJourney("return-audit-recorded", "aud1", "intact", 0)

	// Verify release-quarantined-copy on dmgCopyID (timestamp after the damaged return at dueAt-1h)
	relCtx := libCtx(ctx, "release-quarantined-copy")
	mustDispatch(t, e, relCtx, &catalogcmds.ReleaseQuarantine{CopyId: dmgCopyID, ReleasedAt: timestamppb.New(now.Add(15 * 24 * time.Hour))})
	drainAllOutboxes(relCtx, t, e, &pOff, &cOff, &lOff)

	// Verify lending scenarios
	lp, _, lc := seedReady("lend1")
	loanCtx := libCtx(ctx, "loan-checkout-and-return")
	ll := uuid.NewString()
	mustDispatch(t, e, loanCtx, &lendingcmds.CheckoutCopy{
		LoanId: ll, PatronId: lp, CopyId: lc, CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(now.Add(14 * 24 * time.Hour)),
	})
	drainAllOutboxes(loanCtx, t, e, &pOff, &cOff, &lOff)
	mustDispatch(t, e, loanCtx, &lendingcmds.ReturnCopy{
		LoanId: ll, Condition: "intact", ReturnedAt: timestamppb.New(now.Add(2 * 24 * time.Hour)),
	})
	drainAllOutboxes(loanCtx, t, e, &pOff, &cOff, &lOff)

	if err := e.cmdBus.Dispatch(libCtx(ctx, "checkout-ineligible-patron-rejected"), &lendingcmds.CheckoutCopy{
		LoanId: uuid.NewString(), PatronId: p1, CopyId: lc, CheckedOutAt: timestamppb.New(now),
	}); !command.IsRejected(err) {
		t.Fatalf("expected checkout to erased patron rejected, got %v", err)
	}
	if err := e.cmdBus.Dispatch(libCtx(ctx, "return-already-returned-loan-rejected"), &lendingcmds.ReturnCopy{
		LoanId: ll, Condition: "intact", ReturnedAt: timestamppb.New(now.Add(3 * 24 * time.Hour)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected double return rejected, got %v", err)
	}

	// Verify billing fines and scenarios
	finesRes, err := query.Execute[*billingqueries.ListFinesResult](ctx, e.queryBus, &billingqueries.ListFines{LoanId: ovLoanID})
	if err != nil || finesRes.GetTotal() != 1 || finesRes.GetItems()[0].GetAmountCents() != 450 {
		t.Fatalf("expected 450-cent fine for 3 overdue days, got res=%v err=%v", finesRes, err)
	}
	ovFineID := finesRes.GetItems()[0].GetFineId()
	mustDispatch(t, e, libCtx(ctx, "fine-paid"), &billingcmds.PayFine{FineId: ovFineID, PaidAt: timestamppb.New(now)})

	if err := e.cmdBus.Dispatch(libCtx(ctx, "pay-already-settled-fine-rejected"), &billingcmds.PayFine{
		FineId: ovFineID, PaidAt: timestamppb.New(now.Add(time.Minute)),
	}); !command.IsRejected(err) {
		t.Fatalf("expected double pay rejected, got %v", err)
	}

	bothFines, err := query.Execute[*billingqueries.ListFinesResult](ctx, e.queryBus, &billingqueries.ListFines{LoanId: bothLoanID})
	if err != nil || bothFines.GetTotal() != 1 || bothFines.GetItems()[0].GetAmountCents() != 300 {
		t.Fatalf("expected 300-cent fine for 2 overdue days (damaged+overdue), got res=%v err=%v", bothFines, err)
	}
	mustDispatch(t, e, libCtx(ctx, "fine-waived"), &billingcmds.WaiveFine{
		FineId: bothFines.GetItems()[0].GetFineId(), Reason: "courtesy waiver", WaivedAt: timestamppb.New(now),
	})

	// Verify audit entries exist
	audRes, err := query.Execute[*auditqueries.ListReturnAuditLogsResult](ctx, e.queryBus, &auditqueries.ListReturnAuditLogs{LoanId: bothLoanID})
	if err != nil || audRes.GetTotal() != 1 {
		t.Fatalf("expected audit entry for damaged+overdue return, got res=%v err=%v", audRes, err)
	}

	// Verify catalog copy status query
	cv, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: dmgCopyID})
	if err != nil || cv.GetStatus() != "available" {
		t.Fatalf("expected released copy available, got %v err=%v", cv, err)
	}
	// Verify lending query
	lv, err := query.Execute[*lendingqueries.LoanView](ctx, e.queryBus, &lendingqueries.GetLoan{LoanId: bothLoanID})
	if err != nil || lv.GetOverdueDays() != 2 || lv.GetReturnCondition() != "damaged" {
		t.Fatalf("unexpected loan view: %v err=%v", lv, err)
	}

	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if err := e.rec.WriteSnapshotOrRaw(out); err != nil {
			t.Fatalf("write choreo trace %s: %v", out, err)
		}
		t.Logf("wrote choreo trace to %s", out)
	}
}

func TestPlaintextCanarySecrecyAndErasure(t *testing.T) {
	e := setupEnv(t, false)
	ctx := libCtx(context.Background(), "")
	now := time.Now().UTC()

	canaryEmail := "canary-email-991@secret.example"
	canaryPhone := "CANARY-PHONE-991882"
	canaryAddr := "CANARY-ADDR-7741-Vault-St"

	pid := uuid.NewString()
	mustDispatch(t, e, ctx, &patronscmds.RegisterPatron{
		PatronId: pid, MembershipNumber: "MEM-CANARY-" + pid[:8], FullName: "Canary User",
		Email: canaryEmail, Phone: canaryPhone, Address: canaryAddr, RegisteredAt: timestamppb.New(now),
	})

	// Seed a DLQ row carrying subject_id = pid to verify ErasePatron scrubs DLQ entries.
	patronsDLQ, err := bootstrap.NewDLQStore("patrons")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := patronsDLQ.Record(ctx, e.admin, dlq.NewEntry{
		Queue: "patrons.test", Source: "patrons", OriginalID: uuid.NewString(),
		SubjectID: pid, ErrorClass: "PermanentFailure", ErrorMessage: "test", Attempts: 1,
		Payload: []byte("opaque-ciphertext-bytes"),
	}); err != nil {
		t.Fatalf("seed dlq entry: %v", err)
	}

	// Assert canary plaintext NEVER appears in any table across all 5 schemas.
	tables := []string{
		"patrons.patrons", "patrons.patron_summaries", "patrons.outbox_messages",
		"patrons.encryption_keys", "patrons.encryption_keys_tombstones",
		"patrons.dlq_entries", "patrons.dlq_archive",
	}
	for _, tbl := range tables {
		var dump string
		if err := e.admin.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(string_agg(t::text, ' '), '') FROM %s t`, tbl)).Scan(&dump); err != nil {
			t.Fatalf("scan %s: %v", tbl, err)
		}
		for _, c := range []string{canaryEmail, canaryPhone, canaryAddr} {
			if strings.Contains(dump, c) {
				t.Fatalf("PLAINTEXT CANARY %q LEAKED in table %s", c, tbl)
			}
		}
	}
	if logs := e.logBuf.String(); strings.Contains(logs, canaryEmail) || strings.Contains(logs, canaryPhone) || strings.Contains(logs, canaryAddr) {
		t.Fatalf("PLAINTEXT CANARY LEAKED in logs")
	}

	// Read query returns decrypted contact while active.
	pv, err := query.Execute[*patronsqueries.PatronView](ctx, e.queryBus, &patronsqueries.GetPatron{PatronId: pid})
	if err != nil || pv.GetEmail() != canaryEmail {
		t.Fatalf("expected decrypted email %q, got %v err=%v", canaryEmail, pv, err)
	}

	// ErasePatron destroys DEK with tombstone, nulls PII & email_bidx, and scrubs DLQ payload.
	mustDispatch(t, e, ctx, &patronscmds.ErasePatron{PatronId: pid, ErasedAt: timestamppb.New(now.Add(time.Minute))})

	pvAfter, err := query.Execute[*patronsqueries.PatronView](ctx, e.queryBus, &patronsqueries.GetPatron{PatronId: pid})
	if err != nil || pvAfter.GetStatus() != "erased" || pvAfter.GetEmail() != "" || pvAfter.GetPhone() != "" || pvAfter.GetAddress() != "" {
		t.Fatalf("expected redacted erased patron, got %v err=%v", pvAfter, err)
	}

	var tombs int
	if err := e.admin.QueryRow(ctx, `SELECT COUNT(*) FROM patrons.encryption_keys_tombstones WHERE scope_id = $1`, pid).Scan(&tombs); err != nil || tombs != 1 {
		t.Fatalf("expected 1 tombstone, got %d err=%v", tombs, err)
	}
	var nullCols int
	if err := e.admin.QueryRow(ctx, `SELECT COUNT(*) FROM patrons.patrons WHERE patron_id = $1 AND email_enc IS NULL AND phone_enc IS NULL AND address_enc IS NULL AND email_bidx IS NULL`, pid).Scan(&nullCols); err != nil || nullCols != 1 {
		t.Fatalf("expected nulled PII columns after erasure, got %d err=%v", nullCols, err)
	}
	var unscrubbed int
	if err := e.admin.QueryRow(ctx, `SELECT COUNT(*) FROM patrons.dlq_entries WHERE subject_id = $1 AND payload IS NOT NULL`, pid).Scan(&unscrubbed); err != nil || unscrubbed != 0 {
		t.Fatalf("expected DLQ entries scrubbed, got %d err=%v", unscrubbed, err)
	}
}

type tracingLoanFence struct {
	rec   *choreo.Recorder
	inner *catalogpersist.CopyStore
	out   map[string][]pendingOutbound
}

func (f tracingLoanFence) ApplyLoanTransition(
	ctx context.Context,
	copyID, loanID, fenceState string,
	at time.Time,
	decide func(state catalogdomain.Copy, priorLoanState string) ([]any, error),
) ([]any, error) {
	// Capture emitted events via real inner CopyStore without mutating production behavior.
	emitted, err := f.inner.ApplyLoanTransition(ctx, copyID, loanID, fenceState, at, decide)
	if err != nil {
		return nil, err
	}
	for _, ev := range emitted {
		evName := catalogdomain.EventName(ev)
		if evName == "" {
			continue
		}
		evCtx, recErr := trace.RecordEventEmission(ctx, f.rec, "catalog", evName, map[string]any{"eventVersion": 1, "copyID": copyID})
		if recErr != nil {
			return emitted, recErr
		}
		trace.RecordProjectionUpdate(evCtx, f.rec, "catalog", trace.ProjectionStep{
			Name:      "copy_inventory",
			ReadModel: "catalog.copy_inventory",
			Operation: "upsert",
			Delivery:  choreo.DeliveryInline,
			Metadata:  map[string]any{"copyID": copyID},
		})
		// Bind newly emitted event's TraceState for any outbound ACL step queued for this topic.
		topic := catalogTopicForEvent(evName)
		if topic != "" && f.out != nil {
			hopCtx := context.Background()
			if st, ok := choreo.TraceStateFromContext(evCtx); ok {
				hopCtx = choreo.WithTraceState(hopCtx, st)
			}
			// Replace placeholder ctx captured inside outbox writer (which ran without a WrapStateAdapter event span).
			q := f.out[topic]
			if len(q) > 0 {
				q[len(q)-1] = pendingOutbound{ctx: hopCtx, aclName: evName + " Outbound ACL"}
			}
		}
	}
	return emitted, nil
}

func catalogTopicForEvent(evName string) string {
	switch evName {
	case "CopyAdded":
		return catalogpub.TopicCopyAddedV1
	case "CopyRestocked", "CopyQuarantineReleased":
		return catalogpub.TopicCopyRestockedV1
	case "CopyQuarantined":
		return catalogpub.TopicCopyQuarantinedV1
	case "CopyRetired":
		return catalogpub.TopicCopyRetiredV1
	default:
		return ""
	}
}

func mustDispatch(t *testing.T, e *tracingEnv, ctx context.Context, cmd any) {
	t.Helper()
	if err := e.cmdBus.Dispatch(ctx, cmd); err != nil {
		t.Fatalf("dispatch %T failed: %v", cmd, err)
	}
}

type tracingStandingSync struct {
	rec   *choreo.Recorder
	inner *lendingpersist.StandingStore
}

func (s tracingStandingSync) ApplySync(
	ctx context.Context,
	id string,
	incomingVersion int64,
	decide func(lendingdomain.PatronStanding) ([]any, error),
) ([]any, error) {
	emitted, err := s.inner.ApplySync(ctx, id, incomingVersion, decide)
	if err != nil {
		return nil, err
	}
	for _, ev := range emitted {
		if _, recErr := trace.RecordEventEmission(ctx, s.rec, "lending", lendingdomain.EventName(ev), map[string]any{"eventVersion": 1, "patronID": id}); recErr != nil {
			return emitted, recErr
		}
	}
	return emitted, nil
}

type tracingAvailSync struct {
	rec   *choreo.Recorder
	inner *lendingpersist.AvailabilityStore
}

func (s tracingAvailSync) ApplySync(
	ctx context.Context,
	id string,
	incomingVersion int64,
	decide func(lendingdomain.CopyAvailability) ([]any, error),
) ([]any, error) {
	emitted, err := s.inner.ApplySync(ctx, id, incomingVersion, decide)
	if err != nil {
		return nil, err
	}
	for _, ev := range emitted {
		if _, recErr := trace.RecordEventEmission(ctx, s.rec, "lending", lendingdomain.EventName(ev), map[string]any{"eventVersion": 1, "copyID": id}); recErr != nil {
			return emitted, recErr
		}
	}
	return emitted, nil
}

func TestLendingSourceVersionOverridesFutureTimestamp(t *testing.T) {
	e := setupEnv(t, false)
	ctx := libCtx(context.Background(), "")
	now := time.Now().UTC().Truncate(time.Microsecond)
	future := now.Add(48 * time.Hour)
	cid := uuid.NewString()

	// Seed copy availability at source_version=1
	mustDispatch(t, e, ctx, lendingdomain.RegisterAvailableCopy{CopyID: cid, UpdatedAt: now, SourceVersion: 1})
	// Future-dated quarantine at source_version=3 (simulates caller-supplied future returned_at)
	mustDispatch(t, e, ctx, lendingdomain.MarkCopyUnavailable{CopyID: cid, Reason: "quarantined", UpdatedAt: future, SourceVersion: 3})
	// Server-clock release at source_version=4 MUST succeed despite updated_at < future
	mustDispatch(t, e, ctx, lendingdomain.MarkCopyAvailable{CopyID: cid, UpdatedAt: now.Add(time.Second), SourceVersion: 4})
	// Stale quarantine at source_version=2 with even later timestamp MUST be ignored
	mustDispatch(t, e, ctx, lendingdomain.MarkCopyUnavailable{CopyID: cid, Reason: "quarantined", UpdatedAt: future.Add(48 * time.Hour), SourceVersion: 2})

	var status string
	var srcVer int64
	if err := e.admin.QueryRow(ctx, `SELECT status, source_version FROM lending.copy_availability WHERE copy_id = $1`, cid).Scan(&status, &srcVer); err != nil {
		t.Fatalf("query copy_availability: %v", err)
	}
	if status != "available" || srcVer != 4 {
		t.Fatalf("expected status=available source_version=4, got status=%s source_version=%d", status, srcVer)
	}
}

func TestCatalogOutOfOrderLoanFencing(t *testing.T) {
	e := setupEnv(t, false)
	ctx := libCtx(context.Background(), "")
	now := time.Now().UTC().Truncate(time.Microsecond)

	bookID := uuid.NewString()
	mustDispatch(t, e, ctx, &catalogcmds.AddBook{
		BookId: bookID, Isbn: "978-FENCE-" + bookID[:8], Title: "Fence Book", Author: "Test",
		PublishedYear: 2025, AddedAt: timestamppb.New(now),
	})

	newCopy := func(tag string) string {
		cid := uuid.NewString()
		mustDispatch(t, e, ctx, &catalogcmds.AddCopy{
			CopyId: cid, BookId: bookID, Barcode: "FENCE-" + tag + "-" + cid[:6], AddedAt: timestamppb.New(now),
		})
		return cid
	}

	// Case 1: intact return(L1) arrives BEFORE checkout(L1) -> copy stays available, active_loan_id empty.
	c1, l1 := newCopy("c1"), uuid.NewString()
	mustDispatch(t, e, ctx, catalogdomain.RestockCopy{CopyID: c1, LoanID: l1, RestockedAt: now.Add(2 * time.Second)})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c1, LoanID: l1, CheckedAt: now.Add(1 * time.Second)})
	cv1, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: c1})
	if err != nil || cv1.GetStatus() != "available" || cv1.GetActiveLoanId() != "" {
		t.Fatalf("expected c1 available with empty active_loan_id, got %v err=%v", cv1, err)
	}

	// Case 2: damaged return(L2) arrives BEFORE checkout(L2) -> copy stays quarantined.
	c2, l2 := newCopy("c2"), uuid.NewString()
	mustDispatch(t, e, ctx, catalogdomain.QuarantineCopy{CopyID: c2, LoanID: l2, Reason: "torn", QuarantinedAt: now.Add(2 * time.Second)})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c2, LoanID: l2, CheckedAt: now.Add(1 * time.Second)})
	cv2, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: c2})
	if err != nil || cv2.GetStatus() != "quarantined" {
		t.Fatalf("expected c2 quarantined, got %v err=%v", cv2, err)
	}

	// Case 3: consecutive loan checkout(L4) arrives BEFORE delayed return(L3) -> copy stays checked_out(L4),
	// and redelivered checkout(L3) cannot overwrite L4.
	c3, l3, l4 := newCopy("c3"), uuid.NewString(), uuid.NewString()
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c3, LoanID: l3, CheckedAt: now.Add(1 * time.Second)})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c3, LoanID: l4, CheckedAt: now.Add(3 * time.Second)})
	mustDispatch(t, e, ctx, catalogdomain.RestockCopy{CopyID: c3, LoanID: l3, RestockedAt: now.Add(2 * time.Second)})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c3, LoanID: l3, CheckedAt: now.Add(1 * time.Second)})
	cv3, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: c3})
	if err != nil || cv3.GetStatus() != "checked_out" || cv3.GetActiveLoanId() != l4 {
		t.Fatalf("expected c3 checked_out by %s, got %v err=%v", l4, cv3, err)
	}

	// Case 4: delayed checkout(L5) arriving after RetireCopy stays retired without error.
	c4, l5 := newCopy("c4"), uuid.NewString()
	mustDispatch(t, e, ctx, &catalogcmds.RetireCopy{CopyId: c4, Reason: "lost", RetiredAt: timestamppb.New(now.Add(2 * time.Second))})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c4, LoanID: l5, CheckedAt: now.Add(1 * time.Second)})
	cv4, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: c4})
	if err != nil || cv4.GetStatus() != "retired" {
		t.Fatalf("expected c4 retired, got %v err=%v", cv4, err)
	}

	// Case 5 (DEFECT-R2-1): L2(t=3) checked out and returned(t=4) before unseen delayed checkout(L1, t=1)
	// arrives -> copy must remain available at t=4 with empty active_loan_id.
	c5, l6, l7 := newCopy("c5"), uuid.NewString(), uuid.NewString()
	t3, t4 := now.Add(3*time.Second), now.Add(4*time.Second)
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c5, LoanID: l7, CheckedAt: t3})
	mustDispatch(t, e, ctx, catalogdomain.RestockCopy{CopyID: c5, LoanID: l7, RestockedAt: t4})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c5, LoanID: l6, CheckedAt: now.Add(1 * time.Second)})
	cv5, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: c5})
	if err != nil || cv5.GetStatus() != "available" || cv5.GetActiveLoanId() != "" || !cv5.GetUpdatedAt().AsTime().Equal(t4) {
		t.Fatalf("expected c5 available with empty active_loan_id at %s, got %v err=%v", t4, cv5, err)
	}

	// Case 6 (DEFECT-R4-1): L1 checked out at t=100ms, returned with consumer processing time t=150ms,
	// then immediate re-checkout L2 at producer time t=110ms MUST be accepted (not dropped against updated_at).
	c6, l8, l9 := newCopy("c6"), uuid.NewString(), uuid.NewString()
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c6, LoanID: l8, CheckedAt: now.Add(100 * time.Millisecond)})
	mustDispatch(t, e, ctx, catalogdomain.RestockCopy{CopyID: c6, LoanID: l8, RestockedAt: now.Add(150 * time.Millisecond)})
	mustDispatch(t, e, ctx, catalogdomain.MarkCopyCheckedOut{CopyID: c6, LoanID: l9, CheckedAt: now.Add(110 * time.Millisecond)})
	cv6, err := query.Execute[*catalogqueries.CopyView](ctx, e.queryBus, &catalogqueries.GetCopy{CopyId: c6})
	if err != nil || cv6.GetStatus() != "checked_out" || cv6.GetActiveLoanId() != l9 {
		t.Fatalf("expected c6 checked_out with active_loan_id=%s, got %v err=%v", l9, cv6, err)
	}
}
