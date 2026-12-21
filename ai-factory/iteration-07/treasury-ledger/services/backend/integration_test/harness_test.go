//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/bootstrap"
	eventspb "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/events"
	expensesqueries "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/queries"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/messaging"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/queries"
	deliveryhttp "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/delivery/http"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/migrations"
)

const (
	testWebhookSecret = "whsec-treasury-ledger-test"
	traceContractID   = eventspb.ContractExpenseApprovedV2
)

var (
	testDSN   string
	adminPool *pgxpool.Pool
	rec       *choreo.Recorder
	bankStub  *fakeBank
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	var (
		pgContainer *postgres.PostgresContainer
		dsn         string
		err         error
	)
	if override := strings.TrimSpace(os.Getenv("TREASURY_TEST_DATABASE_URL")); override != "" {
		dsn = override
	} else {
		pgContainer, err = postgres.Run(ctx,
			"postgres:17-alpine",
			postgres.WithDatabase("treasury_test"),
			postgres.WithUsername("postgres"),
			postgres.WithPassword("postgres"),
			postgres.BasicWaitStrategies(),
		)
		if err != nil {
			log.Fatalf("start postgres container: %v", err)
		}
		dsn, err = pgContainer.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			log.Fatalf("postgres connection string: %v", err)
		}
	}
	testDSN = dsn

	adminPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("admin pgxpool: %v", err)
	}
	if err := applyMigrations(ctx, adminPool); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	rec = choreo.NewRecorder()
	bankStub = newFakeBank()

	code := m.Run()

	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if writeErr := rec.WriteSnapshotOrRaw(out); writeErr != nil {
			log.Printf("write choreo trace: %v", writeErr)
			if code == 0 {
				code = 1
			}
		}
	}

	bankStub.server.Close()
	adminPool.Close()
	if pgContainer != nil {
		terminateCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if termErr := pgContainer.Terminate(terminateCtx); termErr != nil {
			log.Printf("terminate postgres container: %v", termErr)
		}
		cancel()
	}
	os.Exit(code)
}

func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		content, readErr := fs.ReadFile(migrations.FS, name)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", name, readErr)
		}
		if _, execErr := pool.Exec(ctx, string(content)); execErr != nil {
			return fmt.Errorf("apply %s: %w", name, execErr)
		}
	}
	return nil
}

func resetDatabase(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := adminPool.Exec(ctx, `
		TRUNCATE TABLE
			expenses.events,
			expenses.stream_heads,
			expenses.snapshots,
			expenses.consumer_instances,
			expenses.consumer_assignments,
			expenses.consumer_checkpoints,
			expenses.consumer_leader_leases,
			expenses.expense_summaries,
			payouts.events,
			payouts.stream_heads,
			payouts.snapshots,
			payouts.consumer_instances,
			payouts.consumer_assignments,
			payouts.consumer_checkpoints,
			payouts.consumer_leader_leases,
			payouts.payout_ledger
		RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

type payoutLedgerLike = queries.PayoutLedgerEntry

type testEnv struct {
	t      *testing.T
	app    *bootstrap.App
	server *httptest.Server
	client *http.Client
	secret []byte
}

func newTestEnv(t *testing.T, traced bool, configure ...func(*bootstrap.Options)) *testEnv {
	t.Helper()
	resetDatabase(t)
	bankStub.Reset()

	opts := bootstrap.Options{
		DSN:               testDSN,
		GatewayBaseURL:    bankStub.URL(),
		BankWebhookSecret: []byte(testWebhookSecret),
		GatewayHTTPClient: &http.Client{Timeout: 5 * time.Second},
		BuildHTTPHandler: func(deps bootstrap.HandlerDeps) http.Handler {
			return deliveryhttp.NewRouter(deliveryhttp.Deps{
				ExpensesCommands:  deps.ExpensesCommands,
				ExpensesQueries:   deps.ExpensesQueries,
				PayoutsCommands:   deps.PayoutsCommands,
				PayoutsQueries:    deps.PayoutsQueries,
				BankWebhookSecret: deps.BankWebhookSecret,
			},
				deliveryhttp.WithHandlerWrapper(deps.WrapHTTPHandler),
				deliveryhttp.WithWebhookHandlerWrapper(deps.WrapWebhookHandler),
			)
		},
	}
	if traced {
		applyTracedOptions(&opts)
	}
	for _, fn := range configure {
		if fn != nil {
			fn(&opts)
		}
	}

	app, err := bootstrap.New(context.Background(), opts)
	if err != nil {
		t.Fatalf("bootstrap.New: %v", err)
	}
	if err := app.Start(context.Background()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	readyCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	if err := app.WaitReady(readyCtx); err != nil {
		cancel()
		_ = app.Close()
		t.Fatalf("app.WaitReady: %v", err)
	}
	cancel()

	server := httptest.NewServer(app.Handler())
	env := &testEnv{
		t:      t,
		app:    app,
		server: server,
		client: &http.Client{Timeout: 10 * time.Second},
		secret: []byte(testWebhookSecret),
	}
	t.Cleanup(func() {
		server.Close()
		if closeErr := app.Close(); closeErr != nil {
			t.Logf("app.Close: %v", closeErr)
		}
	})
	return env
}

func applyTracedOptions(opts *bootstrap.Options) {
	actorExtractor := func(ctx context.Context) string {
		actor, ok := deliveryhttp.ActorFromContext(ctx)
		if !ok {
			return ""
		}
		switch actor.Role {
		case deliveryhttp.RoleEmployee:
			return "Employee"
		case deliveryhttp.RoleManager:
			return "Manager"
		case deliveryhttp.RoleFinanceOps:
			return "FinanceOps"
		default:
			return ""
		}
	}

	opts.ExpensesCommandMiddlewares = []command.Middleware{
		trace.CommandMiddleware(rec, "expenses", trace.WithActorExtractor(actorExtractor)),
	}
	opts.PayoutsCommandMiddlewares = []command.Middleware{
		trace.CommandMiddleware(rec, "payouts", trace.WithActorExtractor(actorExtractor)),
	}
	opts.WrapExpensesEventStore = func(inner store.EventStore) store.EventStore {
		return trace.WrapEventStore(rec, "expenses", inner)
	}
	opts.WrapPayoutsEventStore = func(inner store.EventStore) store.EventStore {
		return trace.WrapEventStore(rec, "payouts", inner)
	}
	opts.WrapExpenseInlineProjection = func(inner cqrspostgres.Projection) cqrspostgres.Projection {
		return trace.WrapInlineProjection(
			rec,
			"expenses",
			"expenses.expense_summaries",
			inner,
			trace.WithProjectionName("expense_summaries"),
			trace.WithReadModel("expenses.expense_summaries"),
			trace.WithOperation("upsert"),
		)
	}
	opts.WrapPayoutLedgerProjection = func(inner consumer.TxProjection) consumer.TxProjection {
		return trace.WrapTxProjection(
			rec,
			"payouts",
			inner,
			trace.WithProjectionName("payout_ledger"),
			trace.WithReadModel("payouts.payout_ledger"),
			trace.WithOperation("upsert"),
		)
	}
	opts.WrapExpenseApprovedRelay = func(inner consumer.Reactor) consumer.Reactor {
		return trace.WrapReactor(rec, "expenses", inner, trace.WithReactorAsRelay())
	}
	opts.WrapBankPayoutPolicy = func(inner consumer.Reactor) consumer.Reactor {
		return trace.WrapReactor(rec, "payouts", inner, trace.WithPolicyName("BankPayoutPolicy"))
	}
	opts.WrapPayoutRecoveryPolicy = func(inner consumer.Reactor) consumer.Reactor {
		return trace.WrapReactor(rec, "payouts", inner, trace.WithPolicyName("PayoutRecoveryPolicy"))
	}
	opts.WrapRelayPublisher = func(inner message.Publisher) message.Publisher {
		return &tracedPublisher{rec: rec, inner: inner}
	}
	opts.WrapExpenseApprovedSubscriberHandler = func(next messaging.SubscriberHandler) messaging.SubscriberHandler {
		return tracedSubscriberHandler(rec, next)
	}
	opts.WrapHTTPHandler = flowKeyHTTPMiddleware
	opts.WrapWebhookHandler = trace.ExternalWebhookMiddleware(
		rec,
		"payouts",
		"BankWebhook",
		trace.WithInboundACL("Bank Webhook ACL"),
		trace.WithWebhookMatcher(func(req *http.Request) bool {
			return req.URL.Path == "/webhooks/bank" && strings.TrimSpace(req.Header.Get("X-Flow")) != ""
		}),
	)
	opts.GatewayHTTPClient = trace.WrapHTTPClient(
		rec,
		"payouts",
		"BankPayoutGateway",
		opts.GatewayHTTPClient,
		trace.WithOutboundACL("Bank Payout ACL"),
	)
}

func flowKeyHTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := strings.TrimSpace(r.Header.Get("X-Flow")); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		next.ServeHTTP(w, r)
	})
}

type tracedPublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracedPublisher) Publish(topic string, messages ...*message.Message) error {
	if topic != eventspb.TopicExpenseApprovedV2 {
		return p.inner.Publish(topic, messages...)
	}
	for _, msg := range messages {
		state, ok := choreo.TraceStateFromContext(msg.Context())
		if !ok || state.FlowKey == "" {
			continue
		}
		if err := p.recordPublish(msg); err != nil {
			return err
		}
	}
	return p.inner.Publish(topic, messages...)
}

func (p *tracedPublisher) Close() error {
	return p.inner.Close()
}

func (p *tracedPublisher) recordPublish(msg *message.Message) error {
	var traceID, flowKey, stepID string
	err := p.rec.BoundedContext("expenses").RunInStep(msg.Context(), &choreo.Step{
		Kind:         choreo.KindBoundary,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Name:         "ExpenseApproved Outbound ACL",
		Contract:     traceContractID,
		Mapping:      "domain.ExpenseApproved -> " + traceContractID,
	}, func(aclCtx context.Context) error {
		childCtx, id := p.rec.BoundedContext("expenses").RecordStepCtx(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryIntegrationEvent,
			Name:         "Expense Approved v2",
			Contract:     traceContractID,
			Mapping:      "Published integration contract",
		})
		stepID = id
		state, _ := choreo.TraceStateFromContext(childCtx)
		traceID = state.TraceID
		flowKey = state.FlowKey
		return nil
	})
	if err != nil {
		return err
	}
	msg.Metadata.Set("_choreo_trace_id", traceID)
	msg.Metadata.Set("_choreo_flow_key", flowKey)
	msg.Metadata.Set("_choreo_parent_step_id", stepID)
	return nil
}

func tracedSubscriberHandler(recorder *choreo.Recorder, next messaging.SubscriberHandler) messaging.SubscriberHandler {
	return func(ctx context.Context, msg *message.Message) error {
		flowKey := msg.Metadata.Get("_choreo_flow_key")
		if flowKey == "" {
			return next(ctx, msg)
		}
		baseCtx := choreo.WithTraceState(ctx, choreo.TraceState{
			TraceID:       msg.Metadata.Get("_choreo_trace_id"),
			CurrentStepID: msg.Metadata.Get("_choreo_parent_step_id"),
			FlowKey:       flowKey,
		})
		return recorder.BoundedContext("payouts").RunInStep(baseCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryInboundACL,
			Name:         "ExpenseApproved Inbound ACL",
			Contract:     traceContractID,
			Mapping:      traceContractID + " -> payouts",
		}, func(aclCtx context.Context) error {
			return recorder.BoundedContext("payouts").RunInStep(aclCtx, &choreo.Step{
				Kind: choreo.KindPolicy,
				Name: "ExpenseApprovedPolicy",
			}, func(policyCtx context.Context) error {
				return next(policyCtx, msg)
			})
		})
	}
}

type fakeBank struct {
	server        *httptest.Server
	mu            sync.Mutex
	defaultStatus int
	defaultBody   string
	rules         map[string]bankRule
	calls         []bankCall
}

type bankRule struct {
	status int
	body   string
}

type bankTransferRequest struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

type bankCall struct {
	Method               string
	Path                 string
	IdempotencyKeyHeader string
	ContentType          string
	Body                 string
	Request              bankTransferRequest
	DecodeError          string
	Status               int
}

func newFakeBank() *fakeBank {
	fb := &fakeBank{
		defaultStatus: http.StatusAccepted,
		defaultBody:   `{"status":"accepted"}`,
		rules:         make(map[string]bankRule),
	}
	fb.server = httptest.NewServer(http.HandlerFunc(fb.handle))
	return fb
}

func (f *fakeBank) URL() string {
	return f.server.URL
}

func (f *fakeBank) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.defaultStatus = http.StatusAccepted
	f.defaultBody = `{"status":"accepted"}`
	f.rules = make(map[string]bankRule)
	f.calls = nil
}

func (f *fakeBank) SetRule(payoutID string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rules[payoutID] = bankRule{status: status, body: body}
}

func (f *fakeBank) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req bankTransferRequest
	decErr := json.Unmarshal(body, &req)

	f.mu.Lock()
	status := f.defaultStatus
	responseBody := f.defaultBody
	if rule, ok := f.rules[req.PayoutID]; ok {
		status = rule.status
		responseBody = rule.body
	}
	call := bankCall{
		Method:               r.Method,
		Path:                 r.URL.Path,
		IdempotencyKeyHeader: r.Header.Get("Idempotency-Key"),
		ContentType:          r.Header.Get("Content-Type"),
		Body:                 string(body),
		Request:              req,
		Status:               status,
	}
	if decErr != nil {
		call.DecodeError = decErr.Error()
	}
	f.calls = append(f.calls, call)
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if status == http.StatusNotFound && responseBody == "" {
		responseBody = `{"error":"not found"}`
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, responseBody)
}

func (f *fakeBank) CallsFor(payoutID string) []bankCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var matched []bankCall
	for _, call := range f.calls {
		if call.Request.PayoutID == payoutID {
			matched = append(matched, call)
		}
	}
	return matched
}

func (f *fakeBank) CallCount(payoutID string) int {
	return len(f.CallsFor(payoutID))
}

type expenseRequest struct {
	ExpenseID   string `json:"expense_id,omitempty"`
	Title       string `json:"title"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

type receiptRequest struct {
	ReceiptID  string `json:"receipt_id"`
	StorageKey string `json:"storage_key"`
}

type rejectRequest struct {
	Reason string `json:"reason"`
}

type webhookRequest struct {
	PayoutID      string `json:"payout_id"`
	WebhookID     string `json:"webhook_id"`
	Status        string `json:"status"`
	BankReference string `json:"bank_reference,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

func actorHeaders(role, actorID, flowKey string) map[string]string {
	headers := map[string]string{
		"X-Actor-ID":   actorID,
		"X-Actor-Role": role,
	}
	if flowKey != "" {
		headers["X-Flow"] = flowKey
	}
	return headers
}

func (e *testEnv) do(
	t *testing.T,
	method,
	path string,
	headers map[string]string,
	body any,
) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		switch typed := body.(type) {
		case []byte:
			reader = bytes.NewReader(typed)
		default:
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			reader = bytes.NewReader(raw)
		}
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("build request %s %s: %v", method, path, err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return resp.StatusCode, respBody
}

func (e *testEnv) submitExpense(
	t *testing.T,
	flowKey,
	actorID,
	expenseID,
	title string,
	amountCents int64,
	currency string,
) (int, []byte) {
	t.Helper()
	return e.do(t, http.MethodPost, "/expenses", actorHeaders(deliveryhttp.RoleEmployee, actorID, flowKey), expenseRequest{
		ExpenseID:   expenseID,
		Title:       title,
		AmountCents: amountCents,
		Currency:    currency,
	})
}

func (e *testEnv) attachReceipt(
	t *testing.T,
	flowKey,
	actorID,
	expenseID,
	receiptID,
	storageKey string,
) (int, []byte) {
	t.Helper()
	return e.do(t, http.MethodPost, "/expenses/"+expenseID+"/receipts",
		actorHeaders(deliveryhttp.RoleEmployee, actorID, flowKey),
		receiptRequest{ReceiptID: receiptID, StorageKey: storageKey})
}

func (e *testEnv) approveExpense(
	t *testing.T,
	flowKey,
	actorID,
	expenseID string,
	costCenter ...string,
) (int, []byte) {
	t.Helper()
	var body any
	if len(costCenter) > 0 {
		body = map[string]string{"cost_center": costCenter[0]}
	}
	return e.do(t, http.MethodPost, "/expenses/"+expenseID+"/approve",
		actorHeaders(deliveryhttp.RoleManager, actorID, flowKey), body)
}

func (e *testEnv) rejectExpense(t *testing.T, flowKey, actorID, expenseID, reason string) (int, []byte) {
	t.Helper()
	return e.do(t, http.MethodPost, "/expenses/"+expenseID+"/reject",
		actorHeaders(deliveryhttp.RoleManager, actorID, flowKey), rejectRequest{Reason: reason})
}

func (e *testEnv) retryPayout(t *testing.T, flowKey, actorID, payoutID string) (int, []byte) {
	t.Helper()
	return e.do(t, http.MethodPost, "/payouts/"+payoutID+"/retry",
		actorHeaders(deliveryhttp.RoleFinanceOps, actorID, flowKey), nil)
}

func (e *testEnv) sendWebhook(t *testing.T, flowKey string, payload webhookRequest) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}
	signature := signWebhook(e.secret, body)
	timestamp := time.Now().UTC().Format(time.RFC3339)
	return e.sendWebhookRaw(t, flowKey, body, signature, timestamp)
}

func (e *testEnv) sendWebhookRaw(
	t *testing.T,
	flowKey string,
	body []byte,
	signature,
	timestamp string,
) (int, []byte) {
	t.Helper()
	headers := map[string]string{
		"X-Bank-Signature": signature,
		"X-Bank-Timestamp": timestamp,
	}
	if flowKey != "" {
		headers["X-Flow"] = flowKey
	}
	return e.do(t, http.MethodPost, "/webhooks/bank", headers, body)
}

func (e *testEnv) getExpenseSummary(t *testing.T, expenseID string) (expensesqueries.ExpenseSummary, int) {
	t.Helper()
	status, body := e.do(t, http.MethodGet, "/expenses/"+expenseID,
		actorHeaders(deliveryhttp.RoleEmployee, "reader", ""), nil)
	if status != http.StatusOK {
		return expensesqueries.ExpenseSummary{}, status
	}
	var summary expensesqueries.ExpenseSummary
	if err := json.Unmarshal(body, &summary); err != nil {
		t.Fatalf("decode expense summary: %v (body=%s)", err, string(body))
	}
	return summary, status
}

func (e *testEnv) getPayoutLedger(t *testing.T, payoutID string) (queries.PayoutLedgerEntry, int) {
	t.Helper()
	status, body := e.do(t, http.MethodGet, "/payouts/"+payoutID,
		actorHeaders(deliveryhttp.RoleEmployee, "reader", ""), nil)
	if status != http.StatusOK {
		return queries.PayoutLedgerEntry{}, status
	}
	var entry queries.PayoutLedgerEntry
	if err := json.Unmarshal(body, &entry); err != nil {
		t.Fatalf("decode payout ledger: %v (body=%s)", err, string(body))
	}
	return entry, status
}

func waitFor(t *testing.T, timeout time.Duration, description string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitForPayoutLedger(
	t *testing.T,
	env *testEnv,
	payoutID string,
	timeout time.Duration,
	description string,
	predicate func(queries.PayoutLedgerEntry) bool,
) queries.PayoutLedgerEntry {
	t.Helper()
	var matched queries.PayoutLedgerEntry
	waitFor(t, timeout, description, func() bool {
		entry, status := env.getPayoutLedger(t, payoutID)
		if status != http.StatusOK {
			return false
		}
		if !predicate(entry) {
			return false
		}
		matched = entry
		return true
	})
	return matched
}

func requireStatus(t *testing.T, got, want int, body []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("status = %d, want %d (body=%s)", got, want, string(body))
	}
}

func signWebhook(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func containsEventType(events []store.PersistedEvent, eventType string) (store.PersistedEvent, bool) {
	for _, event := range events {
		if event.EventType == eventType {
			return event, true
		}
	}
	return store.PersistedEvent{}, false
}
