//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/bootstrap"
	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
	expenseevents "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/events"
	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
	reimbursementdomain "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
	reimbursementqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/public/queries"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/delivery/http/rest"
)

const (
	traceStateMetadataKey      = "choreo_trace_state"
	expenseApprovedContract    = "expense.integration.expense_approved.v1"
	expenseApprovedV1Name      = "Expense Approved v1"
	expenseApprovedOutboundACL = "ExpenseApproved Outbound ACL"
	expenseApprovedInboundACL  = "ExpenseApproved Inbound ACL"
	expenseApprovedPolicyName  = "ExpenseApprovedPolicy"
	bankPayoutPolicyName       = "BankPayoutPolicy"
	bankPayoutOutboundACL      = "BankPayoutGateway Transfer ACL"
	bankPayoutExternalName     = "BankPayoutGateway"
)

var (
	fixturePool   *pgxpool.Pool
	fixtureDSN    string
	traceRecorder *choreo.Recorder
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	container, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("treasury_ledger_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		cancel()
		os.Exit(1)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		terminateContainer(container)
		cancel()
		os.Exit(1)
	}
	pool, err := bootstrap.NewPool(ctx, dsn, 8)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open fixture pool: %v\n", err)
		terminateContainer(container)
		cancel()
		os.Exit(1)
	}
	fixtureDSN = dsn
	fixturePool = pool

	if err := applyMigrations(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "apply migrations: %v\n", err)
		pool.Close()
		terminateContainer(container)
		cancel()
		os.Exit(1)
	}

	traceRecorder = choreo.NewRecorder()
	cancel()

	code := m.Run()
	if code == 0 {
		traceOut := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT"))
		if traceOut != "" || strings.TrimSpace(os.Getenv(choreo.EnvRawDir)) != "" {
			if err := traceRecorder.WriteSnapshotOrRaw(traceOut); err != nil {
				fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", err)
				code = 1
			}
		}
	}

	pool.Close()
	if err := container.Terminate(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func terminateContainer(container *postgres.PostgresContainer) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := container.Terminate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", err)
	}
}

func applyMigrations(ctx context.Context) error {
	migrationsDir := filepath.Join("..", "migrations")
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		sqlBytes, readErr := os.ReadFile(filepath.Join(migrationsDir, name))
		if readErr != nil {
			return fmt.Errorf("read %s: %w", name, readErr)
		}
		if _, execErr := fixturePool.Exec(ctx, string(sqlBytes)); execErr != nil {
			return fmt.Errorf("exec %s: %w", name, execErr)
		}
	}
	return nil
}

func resetDatabase(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := fixturePool.Exec(ctx, `
		TRUNCATE TABLE
			expense.events,
			expense.stream_heads,
			expense.snapshots,
			expense.expense_summaries,
			expense.consumer_instances,
			expense.consumer_assignments,
			expense.consumer_checkpoints,
			expense.consumer_leader_leases,
			reimbursement.events,
			reimbursement.stream_heads,
			reimbursement.reimbursement_summaries,
			reimbursement.consumer_instances,
			reimbursement.consumer_assignments,
			reimbursement.consumer_checkpoints,
			reimbursement.consumer_leader_leases
		RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

type bankHandlerFunc func(call int, r *http.Request) (status int, body string)

type bankCall struct {
	Method         string
	Path           string
	IdempotencyKey string
	Body           string
}

type bankStub struct {
	server *httptest.Server
	mu     sync.Mutex
	calls  []bankCall
}

func newBankStub(t *testing.T, handler bankHandlerFunc) *bankStub {
	t.Helper()
	stub := &bankStub{}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		stub.mu.Lock()
		stub.calls = append(stub.calls, bankCall{
			Method:         r.Method,
			Path:           r.URL.Path,
			IdempotencyKey: r.Header.Get("Idempotency-Key"),
			Body:           string(body),
		})
		callNumber := len(stub.calls)
		stub.mu.Unlock()

		status := http.StatusOK
		responseBody := `{"bank_reference":"BANK-TEST-REF"}`
		if handler != nil {
			status, responseBody = handler(callNumber, r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, responseBody)
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *bankStub) callSnapshot() []bankCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]bankCall, len(s.calls))
	copy(out, s.calls)
	return out
}

type testApp struct {
	t      *testing.T
	server *rest.Server
	bank   *bankStub
}

func newTestApp(t *testing.T, traced bool, bankHandler bankHandlerFunc) *testApp {
	t.Helper()
	resetDatabase(t)
	stub := newBankStub(t, bankHandler)
	baseClient := &http.Client{Timeout: 5 * time.Second}
	opts := bootstrap.Options{
		DSN:               fixtureDSN,
		BankPayoutBaseURL: stub.server.URL,
		PoolMaxConns:      24,
		Clock:             time.Now,
		HTTPClient:        baseClient,
	}
	if traced {
		rec := traceRecorder
		opts.CommandInnerMiddlewares = []command.Middleware{
			stripCommandIDMiddleware(),
			trace.RoutedCommandMiddleware(rec, resolveCommandBC,
				trace.WithCommandNamer(commandDisplayName),
				trace.WithActorExtractor(actorRoleExtractor),
			),
		}
		opts.WrapExpenseStore = func(s store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, "expense", s)
		}
		opts.WrapReimbursementStore = func(s store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, "reimbursement", s)
		}
		opts.WrapExpenseInlineProjection = func(p cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, "expense", "expense.expense_summaries", p)
		}
		opts.WrapReimbursementInlineProjection = func(p cqrspostgres.Projection) cqrspostgres.Projection {
			return trace.WrapInlineProjection(rec, "reimbursement", "reimbursement.reimbursement_summaries", p)
		}
		opts.WrapExpenseRelay = func(r consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, "expense", r, trace.WithReactorAsRelay())
		}
		opts.WrapBankPayoutReactor = func(r consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, "reimbursement", r, trace.WithPolicyName(bankPayoutPolicyName))
		}
		opts.WrapPublisher = func(p message.Publisher) message.Publisher {
			return &tracingPublisher{rec: rec, inner: p}
		}
		opts.WrapSubscriberHandler = func(h message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
			return tracingSubscriberHandler(rec, h)
		}
		opts.HTTPClient = trace.WrapHTTPClient(
			rec,
			"reimbursement",
			bankPayoutExternalName,
			baseClient,
			trace.WithOutboundACL(bankPayoutOutboundACL),
		)
	}

	app, err := bootstrap.New(context.Background(), opts)
	if err != nil {
		t.Fatalf("bootstrap.New: %v", err)
	}
	if err := app.Start(context.Background()); err != nil {
		_ = app.Stop(context.Background())
		t.Fatalf("app.Start: %v", err)
	}
	server := rest.NewServer(app.CommandBus, app.QueryBus)
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if stopErr := app.Stop(stopCtx); stopErr != nil {
			t.Logf("app.Stop: %v", stopErr)
		}
	})
	return &testApp{t: t, server: server, bank: stub}
}

func stripCommandIDMiddleware() command.Middleware {
	return func(next command.UntypedFunc) command.UntypedFunc {
		return func(ctx context.Context, cmd any) error {
			obs, ok := cqrs.ObservabilityFromContext(ctx)
			if ok {
				obs.CommandID = ""
				ctx = cqrs.WithObservability(ctx, obs)
			}
			return next(ctx, cmd)
		}
	}
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case reimbursementdomain.RequestPayout,
		*reimbursementdomain.RequestPayout,
		reimbursementdomain.MarkPayoutSucceeded,
		*reimbursementdomain.MarkPayoutSucceeded,
		reimbursementdomain.MarkPayoutFailed,
		*reimbursementdomain.MarkPayoutFailed:
		return "reimbursement"
	default:
		return "expense"
	}
}

func commandDisplayName(cmd any) string {
	switch cmd.(type) {
	case expensecommands.SubmitExpenseV1, *expensecommands.SubmitExpenseV1:
		return "SubmitExpense"
	case expensecommands.AddReceiptLineV1, *expensecommands.AddReceiptLineV1:
		return "AddReceiptLine"
	case expensecommands.ApproveExpenseV1, *expensecommands.ApproveExpenseV1:
		return "ApproveExpense"
	case expensecommands.RejectExpenseV1, *expensecommands.RejectExpenseV1:
		return "RejectExpense"
	}
	typ := reflect.TypeOf(cmd)
	if typ == nil {
		return "UnknownCommand"
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	return typ.Name()
}

func actorRoleExtractor(ctx context.Context) string {
	actor, ok := rest.ActorFromContext(ctx)
	if !ok {
		return ""
	}
	return string(actor.Role)
}

type serializedTraceState struct {
	TraceID       string `json:"traceId"`
	CurrentStepID string `json:"currentStepId"`
	FlowKey       string `json:"flowKey"`
}

type tracingPublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracingPublisher) Publish(topic string, messages ...*message.Message) error {
	if topic == expenseevents.TopicExpenseApprovedV1 {
		for _, msg := range messages {
			if err := p.recordPublish(msg); err != nil {
				return err
			}
		}
	}
	return p.inner.Publish(topic, messages...)
}

func (p *tracingPublisher) Close() error {
	return p.inner.Close()
}

func (p *tracingPublisher) recordPublish(msg *message.Message) error {
	ctx := msg.Context()
	state, ok := choreo.TraceStateFromContext(ctx)
	if !ok || state.CurrentStepID == "" {
		return nil
	}
	aclCtx, _ := p.rec.BoundedContext("expense").RecordStepCtx(ctx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         expenseApprovedOutboundACL,
		Contract:     expenseApprovedContract,
		Mapping:      "domain.ExpenseApproved -> " + expenseApprovedContract,
	})
	ieCtx, _ := p.rec.BoundedContext("expense").RecordStepCtx(aclCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Name:         expenseApprovedV1Name,
		Contract:     expenseApprovedContract,
		Mapping:      "Published integration contract",
	})
	ieState, ok := choreo.TraceStateFromContext(ieCtx)
	if !ok {
		return nil
	}
	raw, err := json.Marshal(serializedTraceState{
		TraceID:       ieState.TraceID,
		CurrentStepID: ieState.CurrentStepID,
		FlowKey:       ieState.FlowKey,
	})
	if err != nil {
		return err
	}
	msg.Metadata.Set(traceStateMetadataKey, string(raw))
	return nil
}

func tracingSubscriberHandler(rec *choreo.Recorder, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		raw := msg.Metadata.Get(traceStateMetadataKey)
		if strings.TrimSpace(raw) == "" {
			return next(msg)
		}
		var state serializedTraceState
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			return err
		}
		ctx := choreo.WithTraceState(msg.Context(), choreo.TraceState{
			TraceID:       state.TraceID,
			CurrentStepID: state.CurrentStepID,
			FlowKey:       state.FlowKey,
		})
		inCtx, _ := rec.BoundedContext("reimbursement").RecordStepCtx(ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryInboundACL,
			Name:         expenseApprovedInboundACL,
			Contract:     expenseApprovedContract,
			Mapping:      expenseApprovedContract + " -> reimbursement." + expenseApprovedPolicyName,
		})
		policyCtx, _ := rec.BoundedContext("reimbursement").RecordStepCtx(inCtx, &choreo.Step{
			Kind: choreo.KindPolicy,
			Name: expenseApprovedPolicyName,
		})
		msg.SetContext(policyCtx)
		return next(msg)
	}
}

func (a *testApp) do(ctx context.Context, method, path, actorID, role string, body any) (int, []byte) {
	a.t.Helper()
	var reader io.Reader
	switch value := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(value)
	case string:
		reader = strings.NewReader(value)
	default:
		raw, err := json.Marshal(body)
		if err != nil {
			a.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader).WithContext(ctx)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if actorID != "" {
		req.Header.Set("X-Actor-ID", actorID)
	}
	if role != "" {
		req.Header.Set("X-Actor-Role", role)
	}
	recorder := httptest.NewRecorder()
	a.server.ServeHTTP(recorder, req)
	return recorder.Code, recorder.Body.Bytes()
}

func decodeJSONBody[T any](t *testing.T, body []byte) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode JSON response %q: %v", body, err)
	}
	return out
}

func (a *testApp) waitForExpense(expenseID, actorID, role, wantStatus string) expensequeries.ExpenseSummaryV1 {
	a.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last expensequeries.ExpenseSummaryV1
	var lastHTTP int
	for time.Now().Before(deadline) {
		status, body := a.do(context.Background(), http.MethodGet, "/v1/expenses/"+expenseID, actorID, role, nil)
		if status == http.StatusOK {
			summary := decodeJSONBody[expensequeries.ExpenseSummaryV1](a.t, body)
			last = summary
			if summary.Status == wantStatus {
				return summary
			}
		} else {
			lastHTTP = status
		}
		time.Sleep(25 * time.Millisecond)
	}
	a.t.Fatalf("expense %s did not reach status %q (last=%+v http=%d)", expenseID, wantStatus, last, lastHTTP)
	return expensequeries.ExpenseSummaryV1{}
}

func (a *testApp) waitForReimbursement(reimbursementID, actorID, role, wantStatus string) reimbursementqueries.ReimbursementSummaryV1 {
	a.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last reimbursementqueries.ReimbursementSummaryV1
	var lastHTTP int
	for time.Now().Before(deadline) {
		status, body := a.do(context.Background(), http.MethodGet, "/v1/reimbursements/"+reimbursementID, actorID, role, nil)
		if status == http.StatusOK {
			summary := decodeJSONBody[reimbursementqueries.ReimbursementSummaryV1](a.t, body)
			last = summary
			if summary.Status == wantStatus {
				return summary
			}
		} else {
			lastHTTP = status
		}
		time.Sleep(25 * time.Millisecond)
	}
	a.t.Fatalf("reimbursement %s did not reach status %q (last=%+v http=%d)", reimbursementID, wantStatus, last, lastHTTP)
	return reimbursementqueries.ReimbursementSummaryV1{}
}

func scalarInt(t *testing.T, query string, args ...any) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var value int
	if err := fixturePool.QueryRow(ctx, query, args...).Scan(&value); err != nil {
		t.Fatalf("scalar query failed: %v", err)
	}
	return value
}

func streamEventCount(t *testing.T, schema, streamID string) int {
	t.Helper()
	switch schema {
	case "expense":
		return scalarInt(t, `SELECT count(*) FROM expense.events WHERE stream_id = $1`, streamID)
	case "reimbursement":
		return scalarInt(t, `SELECT count(*) FROM reimbursement.events WHERE stream_id = $1`, streamID)
	default:
		t.Fatalf("unknown schema %q", schema)
		return 0
	}
}

func newUUID(t *testing.T) string {
	t.Helper()
	id, err := uuid.NewRandom()
	if err != nil {
		t.Fatalf("generate uuid: %v", err)
	}
	return id.String()
}
