//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/protobuf/proto"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	auditdomain "github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditsubs "github.com/example/library-loans/services/backend/internal/component/audit/infra/subscribers"
	catdomain "github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catsubs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/subscribers"
	catalogcommandsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	finesdomain "github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finessubs "github.com/example/library-loans/services/backend/internal/component/fines/infra/subscribers"
	finescommandsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	fineseventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	lenddomain "github.com/example/library-loans/services/backend/internal/component/lending/domain"
	lendingcommandsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
	lendingeventsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	patdomain "github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patsubs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/subscribers"
	patronscommandsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronseventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/events/v1"
)

type queuedMsg struct {
	evState choreo.TraceState
	aclName string
	topic   string
	msgType string
	bc      string
	eventID string
	payload []byte
	meta    map[string]string
}

type testEnv struct {
	pool    *pgxpool.Pool
	app     *bootstrap.App
	seedApp *bootstrap.App
	rec     *choreo.Recorder
	dbURL   string
	pending []queuedMsg
}

var sharedEnv *testEnv

func TestMain(m *testing.M) {
	ctx := context.Background()
	pgC, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("library_loans"),
		tcpostgres.WithUsername("library"),
		tcpostgres.WithPassword("library"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = pgC.Terminate(ctx) }()

	dbURL, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "connection string: %v\n", err)
		os.Exit(1)
	}
	if err := bootstrap.RunMigrations(ctx, dbURL); err != nil {
		fmt.Fprintf(os.Stderr, "migrations: %v\n", err)
		os.Exit(1)
	}
	pool, err := bootstrap.NewPool(ctx, dbURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pool: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	masterKey := make([]byte, 32)
	bidxKey := make([]byte, 32)
	_, _ = rand.Read(masterKey)
	_, _ = rand.Read(bidxKey)
	crypto, err := bootstrap.NewCrypto(masterKey, bidxKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "crypto: %v\n", err)
		os.Exit(1)
	}

	rec, err := choreo.NewRecorder()
	if err != nil {
		fmt.Fprintf(os.Stderr, "choreo recorder: %v\n", err)
		os.Exit(1)
	}

	env := &testEnv{
		pool:  pool,
		rec:   rec,
		dbURL: dbURL,
	}

	sqlOutbox := bootstrap.NewSQLOutboxWriter(nil)
	makeOutbox := func(eventName, aclName string) *tracingOutbox {
		return &tracingOutbox{
			inner:     sqlOutbox,
			env:       env,
			eventName: eventName,
			aclName:   aclName,
		}
	}

	patOutbox := &routingOutbox{
		writers: map[string]*tracingOutbox{
			patronseventsv1.TopicPatronRegistered: makeOutbox("PatronRegistered", "PatronRegistered Outbound ACL"),
			patronseventsv1.TopicPatronErased:     makeOutbox("PatronErased", "PatronErased Outbound ACL"),
		},
	}
	lendOutbox := &routingOutbox{
		writers: map[string]*tracingOutbox{
			lendingeventsv1.TopicCopyCheckedOut: makeOutbox("CopyCheckedOut", "CopyCheckedOut Outbound ACL"),
			lendingeventsv1.TopicCopyReturned:   makeOutbox("CopyReturned", "CopyReturned Outbound ACL"),
		},
	}
	finesOutbox := &routingOutbox{
		writers: map[string]*tracingOutbox{
			fineseventsv1.TopicLateFeeAssessed: makeOutbox("LateFeeAssessed", "LateFeeAssessed Outbound ACL"),
		},
	}

	innerTraceMW, err := trace.RoutedCommandMiddleware(rec, resolveCommandBC,
		trace.WithCommandNamer(resolveCommandName),
		trace.WithActorExtractor(func(ctx context.Context) string {
			if a, _ := ctx.Value(actorCtxKey{}).(string); a != "" {
				return a
			}
			return "Librarian"
		}),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "trace command middleware: %v\n", err)
		os.Exit(1)
	}
	// Only trace commands belonging to a declared choreo scenario flow (keep seed/setup untraced).
	traceMW := func(next command.UntypedFunc) command.UntypedFunc {
		traced := innerTraceMW(next)
		return func(ctx context.Context, cmd any) error {
			if choreo.FlowKeyFromContext(ctx) == "" {
				if _, ok := choreo.TraceStateFromContext(ctx); !ok {
					return next(ctx, cmd)
				}
			}
			return traced(ctx, cmd)
		}
	}

	app, err := bootstrap.NewApp(pool, crypto, bootstrap.AppOptions{
		InnerCommandMiddleware: []command.Middleware{traceMW},
		PatronsOutbox:          patOutbox,
		LendingOutbox:          lendOutbox,
		FinesOutbox:            finesOutbox,
		WrapPatronAdapter: func(inner persistence.Adapter[patdomain.Patron, any]) (persistence.Adapter[patdomain.Patron, any], error) {
			return trace.WrapStateAdapter(rec, "patrons", inner,
				trace.WithStateEventNamer(eventNamer),
				trace.WithStateEventMetadata(func(_ string, _ any) map[string]any { return map[string]any{"eventVersion": 1} }),
				trace.WithStateInlineProjections(func(_, _ string, _ any) []trace.ProjectionStep {
					return []trace.ProjectionStep{{Name: "patron_directory", ReadModel: "patrons.patron_directory"}}
				}),
			)
		},
		WrapBookAdapter: func(inner persistence.Adapter[catdomain.Book, any]) (persistence.Adapter[catdomain.Book, any], error) {
			return trace.WrapStateAdapter(rec, "catalog", inner,
				trace.WithStateEventNamer(eventNamer),
				trace.WithStateEventMetadata(func(_ string, _ any) map[string]any { return map[string]any{"eventVersion": 1} }),
				trace.WithStateInlineProjections(func(_, _ string, _ any) []trace.ProjectionStep {
					return []trace.ProjectionStep{{Name: "catalog_inventory", ReadModel: "catalog.catalog_inventory"}}
				}),
			)
		},
		WrapCopyAdapter: func(inner persistence.Adapter[catdomain.Copy, any]) (persistence.Adapter[catdomain.Copy, any], error) {
			return trace.WrapStateAdapter(rec, "catalog", inner,
				trace.WithStateEventNamer(eventNamer),
				trace.WithStateEventMetadata(func(_ string, _ any) map[string]any { return map[string]any{"eventVersion": 1} }),
				trace.WithStateInlineProjections(func(_, _ string, _ any) []trace.ProjectionStep {
					return []trace.ProjectionStep{{Name: "catalog_inventory", ReadModel: "catalog.catalog_inventory"}}
				}),
			)
		},
		WrapLoanAdapter: func(inner persistence.Adapter[lenddomain.Loan, any]) (persistence.Adapter[lenddomain.Loan, any], error) {
			return trace.WrapStateAdapter(rec, "lending", inner,
				trace.WithStateEventNamer(eventNamer),
				trace.WithStateEventMetadata(func(_ string, _ any) map[string]any { return map[string]any{"eventVersion": 1} }),
				trace.WithStateInlineProjections(func(_, _ string, _ any) []trace.ProjectionStep {
					return []trace.ProjectionStep{{Name: "patron_loans", ReadModel: "lending.patron_loans"}}
				}),
			)
		},
		WrapFineAdapter: func(inner persistence.Adapter[finesdomain.Fine, any]) (persistence.Adapter[finesdomain.Fine, any], error) {
			return trace.WrapStateAdapter(rec, "fines", inner,
				trace.WithStateEventNamer(eventNamer),
				trace.WithStateEventMetadata(func(_ string, _ any) map[string]any { return map[string]any{"eventVersion": 1} }),
				trace.WithStateInlineProjections(func(_, _ string, _ any) []trace.ProjectionStep {
					return []trace.ProjectionStep{{Name: "patron_fines", ReadModel: "fines.patron_fines"}}
				}),
			)
		},
		WrapAuditAdapter: func(inner persistence.Adapter[auditdomain.AuditEntry, any]) (persistence.Adapter[auditdomain.AuditEntry, any], error) {
			return trace.WrapStateAdapter(rec, "audit", inner,
				trace.WithStateEventNamer(eventNamer),
				trace.WithStateEventMetadata(func(_ string, _ any) map[string]any { return map[string]any{"eventVersion": 1} }),
				trace.WithStateInlineProjections(func(_, _ string, _ any) []trace.ProjectionStep {
					return []trace.ProjectionStep{{Name: "audit_records", ReadModel: "audit.audit_records"}}
				}),
			)
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "new app: %v\n", err)
		os.Exit(1)
	}
	seedApp, err := bootstrap.NewApp(pool, crypto, bootstrap.AppOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "new seed app: %v\n", err)
		os.Exit(1)
	}
	env.app = app
	env.seedApp = seedApp
	sharedEnv = env

	code := m.Run()

	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if err := rec.WriteSnapshotOrRaw(out); err != nil {
			_ = rec.WriteRawFile(out + ".raw.json")
			fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", err)
			code = 1
		}
	}
	os.Exit(code)
}

type routingOutbox struct {
	writers map[string]*tracingOutbox
}

func (r *routingOutbox) PublishTx(ctx context.Context, tx pgx.Tx, topic, msgType, bc, eventID string, payload []byte) error {
	if w, ok := r.writers[topic]; ok {
		return w.PublishTx(ctx, tx, topic, msgType, bc, eventID, payload)
	}
	return fmt.Errorf("unexpected outbox topic %s", topic)
}

type tracingOutbox struct {
	inner     *bootstrap.SQLOutboxWriter
	env       *testEnv
	eventName string
	aclName   string
}

func (o *tracingOutbox) PublishTx(ctx context.Context, tx pgx.Tx, topic, msgType, bc, eventID string, payload []byte) error {
	if err := o.inner.PublishTx(ctx, tx, topic, msgType, bc, eventID, payload); err != nil {
		return err
	}
	evCtx := ctx
	evState, ok := choreo.TraceStateFromContext(evCtx)
	if c, found := trace.StateEventContext(ctx, o.eventName); found {
		evCtx = c
		evState, ok = choreo.TraceStateFromContext(evCtx)
	}
	if !ok || evState.FlowKey == "" {
		evState.FlowKey = choreo.FlowKeyFromContext(ctx)
	}
	meta := map[string]string{
		messaging.MetaKind:    string(messaging.KindEvent),
		messaging.MetaScope:   string(messaging.ScopeContract),
		messaging.MetaType:    msgType,
		messaging.MetaBC:      bc,
		messaging.MetaEventID: eventID,
	}
	o.env.pending = append(o.env.pending, queuedMsg{
		evState: evState, aclName: o.aclName, topic: topic, msgType: msgType, bc: bc, eventID: eventID, payload: payload, meta: meta,
	})
	return nil
}

func runOutboundContract(ctx context.Context, rec *choreo.Recorder, bc, topic, aclName, eventName string, fn func(context.Context) error) error {
	return rec.BoundedContext(bc).RunInStep(ctx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         aclName,
		Contract:     topic,
	}, func(aclCtx context.Context) error {
		return rec.BoundedContext(bc).RunInStep(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         eventName + " v1",
			Contract:     topic,
			Mapping:      "Published integration contract",
		}, fn)
	})
}

func (e *testEnv) drainOutboundOnly(t *testing.T) {
	t.Helper()
	msgs := e.pending
	e.pending = nil
	for _, qm := range msgs {
		if qm.evState.FlowKey != "" {
			baseEvCtx := choreo.WithTraceState(context.Background(), qm.evState)
			if err := runOutboundContract(baseEvCtx, e.rec, qm.bc, qm.topic, qm.aclName, qm.msgType, func(context.Context) error {
				return nil
			}); err != nil {
				t.Fatalf("runOutboundContract %s: %v", qm.topic, err)
			}
		}
	}
}

func (e *testEnv) drainUnguardedOnly(t *testing.T, _ context.Context) {
	t.Helper()
	msgs := e.pending
	e.pending = nil
	for _, qm := range msgs {
		var pubState choreo.TraceState
		baseEvCtx := choreo.WithTraceState(context.Background(), qm.evState)
		if qm.evState.FlowKey != "" {
			if err := runOutboundContract(baseEvCtx, e.rec, qm.bc, qm.topic, qm.aclName, qm.msgType, func(c context.Context) error {
				pubState, _ = choreo.TraceStateFromContext(c)
				return nil
			}); err != nil {
				t.Fatalf("runOutboundContract %s: %v", qm.topic, err)
			}
			qm.meta[messaging.MetaEventID] = pubState.CurrentStepID
			qm.meta[messaging.MetaTraceID] = pubState.TraceID
		}
		switch qm.topic {
		case lendingeventsv1.TopicCopyCheckedOut:
			dispatchSub(t, context.Background(), e, "catalog", qm, pubState, "CopyCheckedOut Inbound ACL", "CopyCheckoutPolicy", catsubs.HandleCopyCheckedOut(e.app.CommandBus))
		case lendingeventsv1.TopicCopyReturned:
			dispatchSub(t, context.Background(), e, "audit", qm, pubState, "CopyReturned Inbound ACL", "ReturnAuditPolicy", auditsubs.HandleCopyReturned(e.app.CommandBus))
		}
	}
}

func (e *testEnv) drainEvents(t *testing.T, ctx context.Context, triggerSuspension bool) {
	t.Helper()
	msgs := e.pending
	e.pending = nil
	for _, qm := range msgs {
		var pubState choreo.TraceState
		baseEvCtx := choreo.WithTraceState(context.Background(), qm.evState)
		if qm.evState.FlowKey != "" {
			if err := runOutboundContract(baseEvCtx, e.rec, qm.bc, qm.topic, qm.aclName, qm.msgType, func(c context.Context) error {
				pubState, _ = choreo.TraceStateFromContext(c)
				return nil
			}); err != nil {
				t.Fatalf("runOutboundContract %s: %v", qm.topic, err)
			}
			qm.meta[messaging.MetaEventID] = pubState.CurrentStepID
			qm.meta[messaging.MetaTraceID] = pubState.TraceID
		}
		switch qm.topic {
		case lendingeventsv1.TopicCopyCheckedOut:
			dispatchSub(t, ctx, e, "catalog", qm, pubState, "CopyCheckedOut Inbound ACL", "CopyCheckoutPolicy", catsubs.HandleCopyCheckedOut(e.app.CommandBus))
		case lendingeventsv1.TopicCopyReturned:
			var ev lendingeventsv1.CopyReturned
			if err := proto.Unmarshal(qm.payload, &ev); err != nil {
				t.Fatalf("unmarshal CopyReturned: %v", err)
			}
			dispatchSub(t, ctx, e, "catalog", qm, pubState, "CopyReturned Inbound ACL", "CopyReturnDispositionPolicy", catsubs.HandleCopyReturned(e.app.CommandBus))
			if ev.GetOverdueDays() > 0 {
				dispatchSub(t, ctx, e, "fines", qm, pubState, "CopyReturned Inbound ACL", "LateFeePolicy", finessubs.HandleCopyReturned(e.app.CommandBus))
				if triggerSuspension {
					e.drainEvents(t, ctx, false)
				} else {
					e.drainOutboundOnly(t)
				}
			}
			dispatchSub(t, ctx, e, "audit", qm, pubState, "CopyReturned Inbound ACL", "ReturnAuditPolicy", auditsubs.HandleCopyReturned(e.app.CommandBus))
		case fineseventsv1.TopicLateFeeAssessed:
			dispatchSub(t, ctx, e, "patrons", qm, pubState, "LateFeeAssessed Inbound ACL", "FineSuspensionPolicy", patsubs.HandleLateFeeAssessed(e.app.CommandBus, e.app.QueryBus))
		}
	}
}

func dispatchSub(
	t *testing.T,
	_ context.Context,
	e *testEnv,
	bc string,
	qm queuedMsg,
	pubState choreo.TraceState,
	aclName string,
	policyName string,
	fn message.NoPublishHandlerFunc,
) {
	t.Helper()
	inBase := choreo.WithTraceState(context.Background(), pubState)
	err := trace.RunInboundContract(inBase, e.rec, bc, qm.topic, aclName, qm.meta, func(inCtx context.Context) error {
		return trace.RunPolicy(inCtx, e.rec, bc, policyName, nil, func(pCtx context.Context) error {
			msg := message.NewMessage(uuid.NewString(), qm.payload)
			for k, v := range qm.meta {
				msg.Metadata.Set(k, v)
			}
			msg.SetContext(pCtx)
			return fn(msg)
		})
	})
	if err != nil {
		t.Fatalf("subscriber %s/%s failed: %v", bc, policyName, err)
	}
}

func (e *testEnv) resetDB(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e.pending = nil
	stmts := []string{
		`TRUNCATE infrastructure.outbox_offsets, infrastructure.outbox_messages, infrastructure.poison_messages, infrastructure.encryption_keys, infrastructure.encryption_keys_tombstones`,
		`TRUNCATE patrons.patron_directory, patrons.patrons`,
		`TRUNCATE catalog.catalog_inventory, catalog.copies, catalog.books`,
		`TRUNCATE lending.patron_loans, lending.loans`,
		`TRUNCATE fines.patron_fines, fines.fines`,
		`TRUNCATE audit.audit_records, audit.audit_entries`,
	}
	for _, s := range stmts {
		if _, err := e.pool.Exec(ctx, s); err != nil {
			t.Fatalf("resetDB %q: %v", s, err)
		}
	}
	e.app.Crypto.CachingKeyring.Invalidate()
}

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case *patronscommandsv1.RegisterPatron, *patronscommandsv1.UpdatePatronContact, *patronscommandsv1.ErasePatron,
		*patronscommandsv1.LiftPatronSuspension, patdomain.SuspendPatron:
		return "patrons"
	case *catalogcommandsv1.AddBook, *catalogcommandsv1.AddCopy, *catalogcommandsv1.ReleaseCopyFromQuarantine, *catalogcommandsv1.RetireCopy,
		catdomain.MarkCopyCheckedOut, catdomain.RestockCopy, catdomain.QuarantineCopy:
		return "catalog"
	case *lendingcommandsv1.CheckoutCopy, *lendingcommandsv1.ReturnCopy:
		return "lending"
	case *finescommandsv1.PayFine, finesdomain.AssessLateFee:
		return "fines"
	case auditdomain.RecordReturnAudit:
		return "audit"
	default:
		return ""
	}
}

func resolveCommandName(cmd any) string {
	switch cmd.(type) {
	case *patronscommandsv1.RegisterPatron:
		return "RegisterPatron"
	case *patronscommandsv1.UpdatePatronContact:
		return "UpdatePatronContact"
	case *patronscommandsv1.ErasePatron:
		return "ErasePatron"
	case patdomain.SuspendPatron:
		return "SuspendPatron"
	case *patronscommandsv1.LiftPatronSuspension:
		return "LiftPatronSuspension"
	case *catalogcommandsv1.AddBook:
		return "AddBook"
	case *catalogcommandsv1.AddCopy:
		return "AddCopy"
	case *catalogcommandsv1.ReleaseCopyFromQuarantine:
		return "ReleaseCopyFromQuarantine"
	case *catalogcommandsv1.RetireCopy:
		return "RetireCopy"
	case catdomain.MarkCopyCheckedOut:
		return "MarkCopyCheckedOut"
	case catdomain.RestockCopy:
		return "RestockCopy"
	case catdomain.QuarantineCopy:
		return "QuarantineCopy"
	case *lendingcommandsv1.CheckoutCopy:
		return "CheckoutCopy"
	case *lendingcommandsv1.ReturnCopy:
		return "ReturnCopy"
	case *finescommandsv1.PayFine:
		return "PayFine"
	case finesdomain.AssessLateFee:
		return "AssessLateFee"
	case auditdomain.RecordReturnAudit:
		return "RecordReturnAudit"
	default:
		return fmt.Sprintf("%T", cmd)
	}
}

func eventNamer(ev any) string {
	t := fmt.Sprintf("%T", ev)
	for i := len(t) - 1; i >= 0; i-- {
		if t[i] == '.' {
			return t[i+1:]
		}
	}
	return t
}
