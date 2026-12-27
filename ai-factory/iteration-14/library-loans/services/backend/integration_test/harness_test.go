//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"

	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditmigrations "github.com/example/library-loans/services/backend/internal/component/audit/infra/migrations"
	auditdb "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	auditsubs "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogmigrations "github.com/example/library-loans/services/backend/internal/component/catalog/infra/migrations"
	catalogdb "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	catalogsubs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	catalogpubv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/events/v1"
	finescqrs "github.com/example/library-loans/services/backend/internal/component/fines/infra/cqrs"
	finesmigrations "github.com/example/library-loans/services/backend/internal/component/fines/infra/migrations"
	finesdb "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	finessubs "github.com/example/library-loans/services/backend/internal/component/fines/infra/subscribers"
	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	finespubv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	loanscqrs "github.com/example/library-loans/services/backend/internal/component/loans/infra/cqrs"
	loansmigrations "github.com/example/library-loans/services/backend/internal/component/loans/infra/migrations"
	loansdb "github.com/example/library-loans/services/backend/internal/component/loans/infra/persistence"
	loanssubs "github.com/example/library-loans/services/backend/internal/component/loans/infra/subscribers"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
	loanspubv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/events/v1"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patronsmigrations "github.com/example/library-loans/services/backend/internal/component/patrons/infra/migrations"
	patronsdb "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	patronssubs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/subscribers"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func actorFromCtx(ctx context.Context) string {
	a, _ := ctx.Value(actorCtxKey{}).(string)
	return a
}

func eventTypeName(ev any) string {
	t := reflect.TypeOf(ev)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}

var (
	sharedPG        *tcpostgres.PostgresContainer
	sharedAdminDSN  string
	sharedMigDSN    string
	sharedRWDSN     string
	sharedRODSN     string
	sharedAdminPool *pgxpool.Pool
	sharedRWPool    *pgxpool.Pool
	sharedROPool    *pgxpool.Pool
	sharedKEK       = make([]byte, 32)
	sharedBIDX      = make([]byte, 32)
)

func TestMain(m *testing.M) {
	if _, err := rand.Read(sharedKEK); err != nil {
		fmt.Fprintf(os.Stderr, "rand kek: %v\n", err)
		os.Exit(1)
	}
	if _, err := rand.Read(sharedBIDX); err != nil {
		fmt.Fprintf(os.Stderr, "rand bidx: %v\n", err)
		os.Exit(1)
	}
	ctx := context.Background()
	pgC, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("library_loans"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres-test-pw"),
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
	sharedPG = pgC

	host, err := pgC.Host(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres host: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	port, err := pgC.MappedPort(ctx, "5432/tcp")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres port: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}

	sharedAdminDSN = fmt.Sprintf("postgres://postgres:postgres-test-pw@%s:%s/library_loans?sslmode=disable", host, port.Port())
	sharedMigDSN = fmt.Sprintf("postgres://app_migrator:mig-test-pw@%s:%s/library_loans?sslmode=disable", host, port.Port())
	sharedRWDSN = fmt.Sprintf("postgres://app_rw:rw-test-pw@%s:%s/library_loans?sslmode=disable", host, port.Port())
	sharedRODSN = fmt.Sprintf("postgres://app_ro:ro-test-pw@%s:%s/library_loans?sslmode=disable", host, port.Port())

	sharedAdminPool, err = pgxpool.New(ctx, sharedAdminDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "admin pool: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}

	if err := provisionRoles(ctx, sharedAdminPool); err != nil {
		fmt.Fprintf(os.Stderr, "provision roles: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	if err := runAllMigrations(ctx, sharedMigDSN); err != nil {
		fmt.Fprintf(os.Stderr, "run migrations: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}

	sharedRWPool, err = pgxpool.New(ctx, sharedRWDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "rw pool: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}
	sharedROPool, err = pgxpool.New(ctx, sharedRODSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ro pool: %v\n", err)
		_ = pgC.Terminate(ctx)
		os.Exit(1)
	}

	code := m.Run()

	sharedROPool.Close()
	sharedRWPool.Close()
	sharedAdminPool.Close()
	_ = pgC.Terminate(ctx)
	os.Exit(code)
}

func provisionRoles(ctx context.Context, admin *pgxpool.Pool) error {
	stmts := []string{
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		`CREATE ROLE app_migrator LOGIN CREATEROLE PASSWORD 'mig-test-pw'`,
		`GRANT CREATE ON DATABASE library_loans TO app_migrator`,
		`CREATE ROLE app_rw LOGIN NOINHERIT PASSWORD 'rw-test-pw'`,
		`CREATE ROLE app_ro LOGIN NOINHERIT PASSWORD 'ro-test-pw'`,
		`CREATE ROLE patrons_worker LOGIN INHERIT PASSWORD 'pw-test'`,
		`CREATE ROLE catalog_worker LOGIN INHERIT PASSWORD 'pw-test'`,
		`CREATE ROLE loans_worker LOGIN INHERIT PASSWORD 'pw-test'`,
		`CREATE ROLE fines_worker LOGIN INHERIT PASSWORD 'pw-test'`,
		`CREATE ROLE audit_worker LOGIN INHERIT PASSWORD 'pw-test'`,
		`CREATE SCHEMA IF NOT EXISTS migrations AUTHORIZATION app_migrator`,
		`REVOKE ALL ON SCHEMA migrations FROM PUBLIC`,
	}
	for _, s := range stmts {
		if _, err := admin.Exec(ctx, s); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	return nil
}

func runAllMigrations(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	bcs := []struct {
		name string
		fsys fs.FS
	}{
		{"patrons", patronsmigrations.Files},
		{"catalog", catalogmigrations.Files},
		{"loans", loansmigrations.Files},
		{"fines", finesmigrations.Files},
		{"audit", auditmigrations.Files},
	}
	for _, bc := range bcs {
		goose.SetBaseFS(bc.fsys)
		goose.SetTableName("migrations.goose_" + bc.name)
		if err := goose.UpContext(ctx, db, "."); err != nil {
			return fmt.Errorf("migrate %s: %w", bc.name, err)
		}
	}
	return nil
}

type queuedMsg struct {
	topic string
	msg   *message.Message
}

type testEnv struct {
	rec        *choreo.Recorder
	crypto     *patronsdb.Crypto
	patronsCmd *command.Bus
	patronsQry *query.Bus
	catalogCmd *command.Bus
	catalogQry *query.Bus
	loansCmd   *command.Bus
	loansQry   *query.Bus
	finesCmd   *command.Bus
	finesQry   *query.Bus
	auditCmd   *command.Bus
	auditQry   *query.Bus

	mu    sync.Mutex
	queue []queuedMsg
	subs  map[string][]subBinding
}

type subBinding struct {
	bc         string
	contract   string
	aclName    string
	policyName string
	handler    message.NoPublishHandlerFunc
}

type tracedOutbox struct {
	inner *outbox.SQLPublisher
	env   *testEnv
}

func (p *tracedOutbox) Publish(ctx context.Context, tx pgx.Tx, topic string, msg *message.Message, bc, aclName string) error {
	evName := topicToDomainEvent(topic, aclName, msg.Payload)
	evCtx := ctx
	if p.env.rec != nil && evName != "" {
		if sc, ok := trace.StateEventContext(ctx, evName); ok {
			evCtx = sc
		}
	}
	if p.env.rec == nil {
		if err := p.inner.Publish(ctx, tx, topic, msg, bc, aclName); err != nil {
			return err
		}
		cloned := msg.Copy()
		cloned.SetContext(context.Background())
		p.env.enqueue(topic, cloned)
		return nil
	}
	return trace.RunOutboundContract(evCtx, p.env.rec, bc, topic, aclName, func(ieCtx context.Context) error {
		if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
			msg.Metadata.Set(messaging.MetaTraceID, st.TraceID)
			msg.Metadata.Set(messaging.MetaEventID, st.CurrentStepID)
		}
		if err := p.inner.Publish(ieCtx, tx, topic, msg, bc, aclName); err != nil {
			return err
		}
		cloned := msg.Copy()
		// Mirror a real broker hop: fresh context carrying only TraceState/FlowKey (never the outer command scope).
		hopCtx := context.Background()
		if fk := choreo.FlowKeyFromContext(ieCtx); fk != "" {
			hopCtx = choreo.WithFlowKey(hopCtx, fk)
		}
		if st, ok := choreo.TraceStateFromContext(ieCtx); ok {
			hopCtx = choreo.WithTraceState(hopCtx, st)
		}
		cloned.SetContext(hopCtx)
		p.env.enqueue(topic, cloned)
		return nil
	})
}

func topicToDomainEvent(topic, aclName string, payload []byte) string {
	switch topic {
	case patronspub.TopicPatronRegistered:
		return "PatronRegistered"
	case patronspub.TopicPatronSuspended:
		return "PatronSuspended"
	case patronspub.TopicPatronReinstated:
		if aclName == "SuspensionOverridden Outbound ACL" {
			return "SuspensionOverridden"
		}
		return "PatronReinstated"
	case patronspub.TopicPatronDataErased:
		return "PatronDataErased"
	case catalogpub.TopicCopyRegistered:
		return "CopyRegistered"
	case catalogpub.TopicCopyAvailabilityChanged:
		var pb catalogpubv1.CopyAvailabilityChanged
		if err := proto.Unmarshal(payload, &pb); err != nil {
			return ""
		}
		switch pb.GetStatus() {
		case "checked_out":
			return "CopyCheckedOut"
		case "quarantined":
			return "CopyQuarantined"
		case "retired":
			return "CopyRetired"
		case "available":
			if pb.LoanId != nil {
				return "CopyRestocked"
			}
			return "CopyReleasedFromQuarantine"
		default:
			return ""
		}
	case loanspub.TopicCopyCheckedOut:
		return "CopyCheckedOut"
	case loanspub.TopicCopyReturned:
		return "CopyReturned"
	case finespub.TopicFineAssessed:
		return "LateFeeAssessed"
	default:
		return ""
	}
}

func (e *testEnv) enqueue(topic string, msg *message.Message) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queue = append(e.queue, queuedMsg{topic: topic, msg: msg})
}

func eventVersionMeta(_ string, _ any) map[string]any {
	return map[string]any{"eventVersion": 1}
}

func shouldSkipFilteredPolicySpan(b subBinding, msg *message.Message) bool {
	if b.bc == "fines" && b.contract == loanspub.TopicCopyReturned {
		var pb loanspubv1.CopyReturned
		if err := proto.Unmarshal(msg.Payload, &pb); err == nil && pb.GetOverdueDays() <= 0 {
			return true
		}
	}
	if b.bc == "patrons" && b.contract == finespub.TopicFineAssessed {
		var pb finespubv1.FineAssessed
		if err := proto.Unmarshal(msg.Payload, &pb); err == nil && pb.GetTotalUnpaidCents() < 1000 {
			return true
		}
	}
	return false
}

func (e *testEnv) drain(t *testing.T) {
	t.Helper()
	for i := 0; i < 64; i++ {
		e.mu.Lock()
		if len(e.queue) == 0 {
			e.mu.Unlock()
			return
		}
		item := e.queue[0]
		e.queue = e.queue[1:]
		e.mu.Unlock()

		bindings := e.subs[item.topic]
		for _, b := range bindings {
			msgCopy := item.msg.Copy()
			msgCopy.SetContext(item.msg.Context())
			if e.rec == nil || shouldSkipFilteredPolicySpan(b, msgCopy) {
				if err := b.handler(msgCopy); err != nil {
					t.Fatalf("subscriber %s (%s) failed: %v", b.bc, b.policyName, err)
				}
				continue
			}
			inErr := trace.RunInboundContract(item.msg.Context(), e.rec, b.bc, b.contract, b.aclName, msgCopy.Metadata, func(inCtx context.Context) error {
				inSt, ok := choreo.TraceStateFromContext(inCtx)
				if !ok {
					return errors.New("missing inbound ACL trace state")
				}
				policyMeta := map[string]string{
					messaging.MetaTraceID: inSt.TraceID,
					messaging.MetaEventID: inSt.CurrentStepID,
				}
				return trace.RunPolicy(inCtx, e.rec, b.bc, b.policyName, policyMeta, func(polCtx context.Context) error {
					msgCopy.SetContext(polCtx)
					return b.handler(msgCopy)
				})
			})
			if inErr != nil {
				t.Fatalf("traced subscriber %s (%s) failed: %v", b.bc, b.policyName, inErr)
			}
		}
	}
	t.Fatal("drain exceeded iteration limit")
}

func newTestEnv(t *testing.T, rec *choreo.Recorder) *testEnv {
	t.Helper()

	crypto, err := patronsdb.NewCrypto(sharedKEK, sharedBIDX)
	if err != nil {
		t.Fatal(err)
	}

	env := &testEnv{
		rec:    rec,
		crypto: crypto,
		subs:   make(map[string][]subBinding),
	}

	mustRole := func(pool *pgxpool.Pool, role string) *schemaiso.RoleScopedPool {
		r, rErr := schemaiso.NewRoleScopedPool(pool, role)
		if rErr != nil {
			t.Fatal(rErr)
		}
		return r
	}

	logger := watermill.NopLogger{}
	pOut := &tracedOutbox{inner: outbox.NewSQLPublisher("patrons.outbox", "patrons_outbox_forwarder", logger), env: env}
	cOut := &tracedOutbox{inner: outbox.NewSQLPublisher("catalog.outbox", "catalog_outbox_forwarder", logger), env: env}
	lOut := &tracedOutbox{inner: outbox.NewSQLPublisher("loans.outbox", "loans_outbox_forwarder", logger), env: env}
	fOut := &tracedOutbox{inner: outbox.NewSQLPublisher("fines.outbox", "fines_outbox_forwarder", logger), env: env}

	pAdapter := patronsdb.NewAdapter(mustRole(sharedRWPool, "patrons_rw"), crypto, pOut)
	cAdapter := catalogdb.NewAdapter(mustRole(sharedRWPool, "catalog_rw"), cOut)
	lCheckAdapter := loansdb.NewCheckoutAdapter(mustRole(sharedRWPool, "loans_rw"), lOut)
	lRetAdapter := loansdb.NewLoanAdapter(mustRole(sharedRWPool, "loans_rw"), lOut)
	lPatronAdapter := loansdb.NewPatronEligibilityAdapter(mustRole(sharedRWPool, "loans_rw"))
	lCopyAdapter := loansdb.NewCopyAvailabilityAdapter(mustRole(sharedRWPool, "loans_rw"))
	fAdapter := finesdb.NewAdapter(mustRole(sharedRWPool, "fines_rw"), fOut)
	aAdapter := auditdb.NewAdapter(mustRole(sharedRWPool, "audit_rw"))

	var pMW, cMW, lMW, fMW, aMW []command.Middleware
	if rec != nil {
		wrap := func(bc string, fn func() (command.Middleware, error)) []command.Middleware {
			mw, mwErr := fn()
			if mwErr != nil {
				t.Fatalf("cmd middleware %s: %v", bc, mwErr)
			}
			return []command.Middleware{mw}
		}
		pMW = wrap("patrons", func() (command.Middleware, error) {
			return trace.CommandMiddleware(rec, "patrons", trace.WithActorExtractor(actorFromCtx))
		})
		cMW = wrap("catalog", func() (command.Middleware, error) {
			return trace.CommandMiddleware(rec, "catalog", trace.WithActorExtractor(actorFromCtx))
		})
		lMW = wrap("loans", func() (command.Middleware, error) {
			return trace.CommandMiddleware(rec, "loans", trace.WithActorExtractor(actorFromCtx))
		})
		fMW = wrap("fines", func() (command.Middleware, error) {
			return trace.CommandMiddleware(rec, "fines", trace.WithActorExtractor(actorFromCtx))
		})
		aMW = wrap("audit", func() (command.Middleware, error) {
			return trace.CommandMiddleware(rec, "audit")
		})

		var wErr error
		pAdapter, wErr = trace.WrapStateAdapter(rec, "patrons", pAdapter,
			trace.WithStateEventNamer(eventTypeName),
			trace.WithStateEventMetadata(eventVersionMeta),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_profiles", ReadModel: "patrons.patron_profiles", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"patron_id": id}}}
			}))
		if wErr != nil {
			t.Fatal(wErr)
		}
		cAdapter, wErr = trace.WrapStateAdapter(rec, "catalog", cAdapter,
			trace.WithStateEventNamer(eventTypeName),
			trace.WithStateEventMetadata(eventVersionMeta),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "catalog_copies", ReadModel: "catalog.catalog_copies", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"copy_id": id}}}
			}))
		if wErr != nil {
			t.Fatal(wErr)
		}
		lCheckAdapter, wErr = trace.WrapStateAdapter(rec, "loans", lCheckAdapter,
			trace.WithStateEventNamer(eventTypeName),
			trace.WithStateEventMetadata(eventVersionMeta),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_loans", ReadModel: "loans.patron_loans", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"loan_id": id}}}
			}))
		if wErr != nil {
			t.Fatal(wErr)
		}
		lRetAdapter, wErr = trace.WrapStateAdapter(rec, "loans", lRetAdapter,
			trace.WithStateEventNamer(eventTypeName),
			trace.WithStateEventMetadata(eventVersionMeta),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_loans", ReadModel: "loans.patron_loans", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"loan_id": id}}}
			}))
		if wErr != nil {
			t.Fatal(wErr)
		}
		lPatronAdapter, wErr = trace.WrapStateAdapter(rec, "loans", lPatronAdapter, trace.WithStateEventNamer(eventTypeName), trace.WithStateEventMetadata(eventVersionMeta))
		if wErr != nil {
			t.Fatal(wErr)
		}
		lCopyAdapter, wErr = trace.WrapStateAdapter(rec, "loans", lCopyAdapter, trace.WithStateEventNamer(eventTypeName), trace.WithStateEventMetadata(eventVersionMeta))
		if wErr != nil {
			t.Fatal(wErr)
		}
		fAdapter, wErr = trace.WrapStateAdapter(rec, "fines", fAdapter,
			trace.WithStateEventNamer(eventTypeName),
			trace.WithStateEventMetadata(eventVersionMeta),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "patron_fines", ReadModel: "fines.patron_fines", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"fine_id": id}}}
			}))
		if wErr != nil {
			t.Fatal(wErr)
		}
		aAdapter, wErr = trace.WrapStateAdapter(rec, "audit", aAdapter,
			trace.WithStateEventNamer(eventTypeName),
			trace.WithStateEventMetadata(eventVersionMeta),
			trace.WithStateInlineProjections(func(id, _ string, _ any) []trace.ProjectionStep {
				return []trace.ProjectionStep{{Name: "audit_records", ReadModel: "audit.audit_records", Operation: "upsert", Delivery: choreo.DeliveryInline, Metadata: map[string]any{"record_id": id}}}
			}))
		if wErr != nil {
			t.Fatal(wErr)
		}
	}

	env.patronsCmd, err = cqrsbus.NewCommandBus(patronscqrs.ClassifyError, pMW...)
	if err != nil {
		t.Fatal(err)
	}
	if err := patronscqrs.RegisterCommandHandlers(env.patronsCmd, pAdapter); err != nil {
		t.Fatal(err)
	}
	env.patronsQry, err = cqrsbus.NewQueryBus()
	if err != nil {
		t.Fatal(err)
	}
	if err := patronscqrs.RegisterQueryHandlers(env.patronsQry, patronsdb.NewQueryStore(mustRole(sharedROPool, "patrons_ro"), crypto)); err != nil {
		t.Fatal(err)
	}

	env.catalogCmd, err = cqrsbus.NewCommandBus(catalogcqrs.ClassifyError, cMW...)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalogcqrs.RegisterCommandHandlers(env.catalogCmd, cAdapter); err != nil {
		t.Fatal(err)
	}
	env.catalogQry, err = cqrsbus.NewQueryBus()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalogcqrs.RegisterQueryHandlers(env.catalogQry, catalogdb.NewQueryStore(mustRole(sharedROPool, "catalog_ro"))); err != nil {
		t.Fatal(err)
	}

	env.loansCmd, err = cqrsbus.NewCommandBus(loanscqrs.ClassifyError, lMW...)
	if err != nil {
		t.Fatal(err)
	}
	if err := loanscqrs.RegisterCommandHandlers(env.loansCmd, lCheckAdapter, lRetAdapter, lPatronAdapter, lCopyAdapter); err != nil {
		t.Fatal(err)
	}
	env.loansQry, err = cqrsbus.NewQueryBus()
	if err != nil {
		t.Fatal(err)
	}
	if err := loanscqrs.RegisterQueryHandlers(env.loansQry, loansdb.NewQueryStore(mustRole(sharedROPool, "loans_ro"))); err != nil {
		t.Fatal(err)
	}

	env.finesCmd, err = cqrsbus.NewCommandBus(finescqrs.ClassifyError, fMW...)
	if err != nil {
		t.Fatal(err)
	}
	if err := finescqrs.RegisterCommandHandlers(env.finesCmd, fAdapter); err != nil {
		t.Fatal(err)
	}
	env.finesQry, err = cqrsbus.NewQueryBus()
	if err != nil {
		t.Fatal(err)
	}
	if err := finescqrs.RegisterQueryHandlers(env.finesQry, finesdb.NewQueryStore(mustRole(sharedROPool, "fines_ro"))); err != nil {
		t.Fatal(err)
	}

	env.auditCmd, err = cqrsbus.NewCommandBus(auditcqrs.ClassifyError, aMW...)
	if err != nil {
		t.Fatal(err)
	}
	if err := auditcqrs.RegisterCommandHandlers(env.auditCmd, aAdapter); err != nil {
		t.Fatal(err)
	}
	env.auditQry, err = cqrsbus.NewQueryBus()
	if err != nil {
		t.Fatal(err)
	}
	if err := auditcqrs.RegisterQueryHandlers(env.auditQry, auditdb.NewQueryStore(mustRole(sharedROPool, "audit_ro"))); err != nil {
		t.Fatal(err)
	}

	// Register real production subscriber handlers.
	env.subs[patronspub.TopicPatronRegistered] = []subBinding{
		{bc: "loans", contract: patronspub.TopicPatronRegistered, aclName: "PatronRegistered Loans Inbound ACL", policyName: "PatronStatusSyncPolicy", handler: loanssubs.NewPatronRegisteredHandler(env.loansCmd)},
	}
	env.subs[patronspub.TopicPatronSuspended] = []subBinding{
		{bc: "loans", contract: patronspub.TopicPatronSuspended, aclName: "PatronSuspended Loans Inbound ACL", policyName: "PatronStatusSyncPolicy", handler: loanssubs.NewPatronSuspendedHandler(env.loansCmd)},
	}
	env.subs[patronspub.TopicPatronReinstated] = []subBinding{
		{bc: "loans", contract: patronspub.TopicPatronReinstated, aclName: "PatronReinstated Loans Inbound ACL", policyName: "PatronStatusSyncPolicy", handler: loanssubs.NewPatronReinstatedHandler(env.loansCmd)},
	}
	env.subs[patronspub.TopicPatronDataErased] = []subBinding{
		{bc: "loans", contract: patronspub.TopicPatronDataErased, aclName: "PatronDataErased Loans Inbound ACL", policyName: "PatronStatusSyncPolicy", handler: loanssubs.NewPatronDataErasedHandler(env.loansCmd)},
	}
	env.subs[catalogpub.TopicCopyRegistered] = []subBinding{
		{bc: "loans", contract: catalogpub.TopicCopyRegistered, aclName: "CopyRegistered Loans Inbound ACL", policyName: "CopyAvailabilitySyncPolicy", handler: loanssubs.NewCopyRegisteredHandler(env.loansCmd)},
	}
	env.subs[catalogpub.TopicCopyAvailabilityChanged] = []subBinding{
		{bc: "loans", contract: catalogpub.TopicCopyAvailabilityChanged, aclName: "CopyAvailability Loans Inbound ACL", policyName: "CopyAvailabilitySyncPolicy", handler: loanssubs.NewCopyAvailabilityChangedHandler(env.loansCmd)},
	}
	env.subs[loanspub.TopicCopyCheckedOut] = []subBinding{
		{bc: "catalog", contract: loanspub.TopicCopyCheckedOut, aclName: "CopyCheckedOut Inbound ACL", policyName: "CheckoutStatusPolicy", handler: catalogsubs.NewCopyCheckedOutHandler(env.catalogCmd)},
		{bc: "audit", contract: loanspub.TopicCopyCheckedOut, aclName: "CopyCheckedOut Audit Inbound ACL", policyName: "CheckoutAuditPolicy", handler: auditsubs.NewCopyCheckedOutHandler(env.auditCmd)},
	}
	env.subs[loanspub.TopicCopyReturned] = []subBinding{
		{bc: "catalog", contract: loanspub.TopicCopyReturned, aclName: "CopyReturned Catalog Inbound ACL", policyName: "ReturnDispositionPolicy", handler: catalogsubs.NewCopyReturnedHandler(env.catalogCmd)},
		{bc: "fines", contract: loanspub.TopicCopyReturned, aclName: "CopyReturned Fines Inbound ACL", policyName: "LateFeePolicy", handler: finessubs.NewCopyReturnedHandler(env.finesCmd)},
		{bc: "audit", contract: loanspub.TopicCopyReturned, aclName: "CopyReturned Audit Inbound ACL", policyName: "ReturnAuditPolicy", handler: auditsubs.NewCopyReturnedHandler(env.auditCmd)},
	}
	env.subs[finespub.TopicFineAssessed] = []subBinding{
		{bc: "patrons", contract: finespub.TopicFineAssessed, aclName: "FineAssessed Patrons Inbound ACL", policyName: "UnpaidFinesSuspensionPolicy", handler: patronssubs.NewFineAssessedHandler(env.patronsCmd)},
	}
	return env
}

func writeTraceIfRequested(t *testing.T, rec *choreo.Recorder) {
	t.Helper()
	out := filepath.Clean(os.Getenv("CHOREO_TRACE_OUT"))
	if out == "." || out == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o750); err != nil { //nolint:gosec // operator-provided trace output path in integration test
		t.Fatalf("mkdir trace dir: %v", err)
	}
	if err := rec.WriteSnapshotOrRaw(out, choreo.WithPruneSupersededRetries()); err != nil {
		t.Fatalf("write choreo trace: %v", err)
	}
}
