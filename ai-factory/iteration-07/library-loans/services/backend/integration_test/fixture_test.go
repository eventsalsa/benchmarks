//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/bootstrap"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	messaging "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
	deliveryhttp "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

const (
	boundedContext                = "lending"
	flowHeader                    = "X-Choreo-Flow-Key"
	headerTraceID                 = "choreo_trace_id"
	headerFlowKey                 = "choreo_flow_key"
	headerParentStep              = "choreo_parent_step_id"
	lateReturnRecordedHandlerName = "late_return_recorded_subscriber"
	patronLateFeesHandlerName     = "patron_late_fees_projector"
	contractLoanReturnedV1        = "lending.integration.loan_returned.v1"
	contractLateReturnRecordedV1  = "lending.integration.late_return_recorded.v1"
	untracedTrackerKey            = "untraced"
)

var baseClockTime = time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)

type integrationFixture struct {
	pool     *pgxpool.Pool
	app      *bootstrap.App
	server   *httptest.Server
	recorder *choreo.Recorder
	clock    *testClock
	tracker  *handlerTracker
	observer *loanReturnedObserver
	secret   []byte
}

var fx *integrationFixture

func TestMain(m *testing.M) {
	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("lending"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(90*time.Second),
		),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Fatalf("container connection string: %v", err)
	}

	recorder := choreo.NewRecorder()
	clock := newTestClock(baseClockTime)
	tracker := newHandlerTracker()
	secret := []byte("library-loans-integration-test-hmac-secret")

	app, err := bootstrap.New(ctx, bootstrap.Config{
		DatabaseURL: dsn,
		HMACSecret:  secret,
		Clock:       clock.Now,
		CommandMiddlewares: []command.Middleware{
			traceCommandMiddleware(recorder),
			txBufferMiddleware(recorder),
		},
		OutboxDecorator:      traceOutboxDecorator(recorder),
		SubscriberMiddleware: traceSubscriberMiddleware(recorder, tracker),
	})
	if err != nil {
		log.Fatalf("wire app: %v", err)
	}
	if err := bootstrap.Migrate(ctx, app.Pool); err != nil {
		log.Fatalf("apply schema: %v", err)
	}
	if _, err := app.Pool.Exec(ctx, `
		INSERT INTO watermill_offsets_lending_outbox (
			consumer_group, offset_acked, last_processed_transaction_id
		) VALUES ($1, 0, CAST('0' AS xid8))
		ON CONFLICT (consumer_group) DO NOTHING`,
		messaging.ForwarderConsumerGroup,
	); err != nil {
		log.Fatalf("seed outbox offset: %v", err)
	}

	observer := newLoanReturnedObserver()
	observerCtx, stopObserver := context.WithCancel(ctx)
	loanReturnedMessages, err := app.Broker.Subscribe(observerCtx, publiceventsv1.TopicLoanReturnedV1)
	if err != nil {
		log.Fatalf("subscribe loan returned observer: %v", err)
	}
	observerDone := make(chan struct{})
	go func() {
		defer close(observerDone)
		for {
			select {
			case msg, ok := <-loanReturnedMessages:
				if !ok {
					return
				}
				observer.consume(msg)
			case <-observerCtx.Done():
				return
			}
		}
	}()

	routerErrCh := make(chan error, 1)
	go func() {
		routerErrCh <- app.Router.Run(ctx)
	}()
	select {
	case <-app.Router.Running():
	case err := <-routerErrCh:
		log.Fatalf("router exited before running: %v", err)
	case <-time.After(30 * time.Second):
		log.Fatal("timed out waiting for router")
	}

	server := httptest.NewServer(flowHeaderMiddleware(app.Handler))
	fx = &integrationFixture{
		pool:     app.Pool,
		app:      app,
		server:   server,
		recorder: recorder,
		clock:    clock,
		tracker:  tracker,
		observer: observer,
		secret:   secret,
	}

	code := m.Run()

	server.Close()
	if err := app.Router.Close(); err != nil {
		log.Printf("close router: %v", err)
	}
	select {
	case err := <-routerErrCh:
		if err != nil {
			log.Printf("router run error: %v", err)
		}
	case <-time.After(15 * time.Second):
		log.Printf("timed out waiting for router shutdown")
	}
	stopObserver()
	<-observerDone
	app.Pool.Close()
	if err := container.Terminate(context.Background()); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}

	if os.Getenv(choreo.EnvRawDir) != "" || os.Getenv("CHOREO_TRACE_OUT") != "" {
		if err := recorder.WriteSnapshotOrRaw(os.Getenv("CHOREO_TRACE_OUT")); err != nil {
			log.Printf("export choreo trace: %v", err)
			if code == 0 {
				code = 1
			}
		}
	}
	os.Exit(code)
}

func flowHeaderMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := r.Header.Get(flowHeader); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		next.ServeHTTP(w, r)
	})
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock(start time.Time) *testClock {
	return &testClock{now: start}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Set(ts time.Time) {
	c.mu.Lock()
	c.now = ts
	c.mu.Unlock()
}

type handlerTracker struct {
	mu     sync.Mutex
	counts map[string]int
}

func newHandlerTracker() *handlerTracker {
	return &handlerTracker{counts: map[string]int{}}
}

func trackerKey(handlerName, key string) string {
	return handlerName + "\x00" + key
}

func (h *handlerTracker) Record(handlerName, key string) {
	h.mu.Lock()
	h.counts[trackerKey(handlerName, key)]++
	h.mu.Unlock()
}

func (h *handlerTracker) Count(handlerName, key string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.counts[trackerKey(handlerName, key)]
}

func (h *handlerTracker) Reset() {
	h.mu.Lock()
	h.counts = map[string]int{}
	h.mu.Unlock()
}

func (h *handlerTracker) WaitFor(t *testing.T, handlerName, key string, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if got := h.Count(handlerName, key); got >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf(
				"timed out waiting for handler %s key %q count %d (got %d)",
				handlerName, key, want, h.Count(handlerName, key),
			)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

type loanReturnedObserver struct {
	mu         sync.Mutex
	events     map[string]*publiceventsv1.LoanReturnedEvent
	counts     map[string]int
	decodeErrs []error
}

func newLoanReturnedObserver() *loanReturnedObserver {
	return &loanReturnedObserver{
		events: map[string]*publiceventsv1.LoanReturnedEvent{},
		counts: map[string]int{},
	}
}

func (o *loanReturnedObserver) consume(msg *message.Message) {
	defer msg.Ack()
	var event publiceventsv1.LoanReturnedEvent
	if err := proto.Unmarshal(msg.Payload, &event); err != nil {
		o.mu.Lock()
		o.decodeErrs = append(o.decodeErrs, err)
		o.mu.Unlock()
		return
	}
	o.mu.Lock()
	o.events[event.GetLoanId()] = &event
	o.counts[event.GetLoanId()]++
	o.mu.Unlock()
}

func (o *loanReturnedObserver) WaitFor(t *testing.T, loanID string, want int) *publiceventsv1.LoanReturnedEvent {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		o.mu.Lock()
		count := o.counts[loanID]
		event := o.events[loanID]
		var decodeErr error
		if count < want && len(o.decodeErrs) > 0 {
			decodeErr = o.decodeErrs[0]
		}
		o.mu.Unlock()
		if count >= want {
			return event
		}
		if decodeErr != nil {
			t.Fatalf("decode LoanReturnedEvent for loan_id=%s: %v", loanID, decodeErr)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for LoanReturnedEvent loan_id=%s count=%d (got %d)", loanID, want, count)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

type txBufferContextKey struct{}

func txBufferMiddleware(rec *choreo.Recorder) command.Middleware {
	return func(next command.UntypedFunc) command.UntypedFunc {
		return func(ctx context.Context, cmd any) error {
			buf := trace.NewTxBuffer(rec, boundedContext)
			ctx = context.WithValue(ctx, txBufferContextKey{}, buf)
			err := next(ctx, cmd)
			if err != nil {
				buf.Discard()
				return err
			}
			buf.Commit()
			return nil
		}
	}
}

func traceCommandMiddleware(rec *choreo.Recorder) command.Middleware {
	traced := trace.CommandMiddleware(
		rec,
		boundedContext,
		trace.WithActorExtractor(deliveryhttp.ActorFromContext),
		trace.WithRejectionClassifier(command.IsRejected),
	)
	return func(next command.UntypedFunc) command.UntypedFunc {
		tracedNext := traced(next)
		return func(ctx context.Context, cmd any) error {
			if _, ok := choreo.TraceStateFromContext(ctx); !ok && choreo.FlowKeyFromContext(ctx) == "" {
				return next(ctx, cmd)
			}
			return tracedNext(ctx, cmd)
		}
	}
}

func traceOutboxDecorator(rec *choreo.Recorder) func(persistence.OutboxWriter) persistence.OutboxWriter {
	bc := rec.BoundedContext(boundedContext)
	return func(inner persistence.OutboxWriter) persistence.OutboxWriter {
		return &tracedOutboxWriter{inner: inner, bc: bc}
	}
}

type tracedOutboxWriter struct {
	inner persistence.OutboxWriter
	bc    *choreo.BoundedContext
}

func (w *tracedOutboxWriter) WriteEvent(
	ctx context.Context,
	tx pgx.Tx,
	event eventsv1.Event,
	metadata map[string]string,
) error {
	buf, hasBuf := ctx.Value(txBufferContextKey{}).(*trace.TxBuffer)
	if !hasBuf {
		return w.inner.WriteEvent(ctx, tx, event, metadata)
	}
	if _, ok := choreo.TraceStateFromContext(ctx); !ok {
		return w.inner.WriteEvent(ctx, tx, event, metadata)
	}

	eventID := metadata["event_id"]
	evtCtx := buf.RecordEventEmission(
		ctx,
		event.EventName(),
		map[string]any{"event_id": eventID},
		trace.WithEventStepID(eventID),
	)
	state, hasState := choreo.TraceStateFromContext(evtCtx)
	if hasState {
		metadata[headerTraceID] = state.TraceID
		metadata[headerFlowKey] = state.FlowKey
		metadata[headerParentStep] = state.CurrentStepID
	}

	switch event.(type) {
	case eventsv1.CopyRegistered, eventsv1.CopyCheckedOut, eventsv1.LoanReturned:
		buf.RecordProjectionUpdate(evtCtx, trace.ProjectionStep{
			Name:      "copy_catalog",
			ReadModel: "lending.copy_catalog",
			Operation: "upsert",
			Delivery:  "inline",
		})
	}

	switch event.(type) {
	case eventsv1.LoanReturned:
		integrationStepID := w.recordBoundary(
			evtCtx,
			"LoanReturned Outbound ACL",
			"LoanReturned v1",
			contractLoanReturnedV1,
		)
		if hasState {
			metadata[headerParentStep] = integrationStepID
		}
	case eventsv1.LateReturnRecorded:
		integrationStepID := w.recordBoundary(
			evtCtx,
			"LateReturnRecorded Outbound ACL",
			"LateReturnRecorded v1",
			contractLateReturnRecordedV1,
		)
		if hasState {
			metadata[headerParentStep] = integrationStepID
		}
	}

	return w.inner.WriteEvent(ctx, tx, event, metadata)
}

func (w *tracedOutboxWriter) recordBoundary(evtCtx context.Context, aclName, contractName, contract string) string {
	aclCtx, _ := w.bc.RecordStepCtx(evtCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         aclName,
		Contract:     contract,
		BoundaryRole: choreo.BoundaryOutboundACL,
		Outcome:      choreo.OutcomeSucceeded,
	})
	_, integrationStepID := w.bc.RecordStepCtx(aclCtx, &choreo.Step{
		Kind:         choreo.KindBoundary,
		Name:         contractName,
		Contract:     contract,
		BoundaryRole: choreo.BoundaryIntegrationEvent,
		Outcome:      choreo.OutcomeSucceeded,
	})
	return integrationStepID
}

func traceSubscriberMiddleware(
	rec *choreo.Recorder,
	tracker *handlerTracker,
) func(string, message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
	bc := rec.BoundedContext(boundedContext)
	return func(handlerName string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
		return func(msg *message.Message) error {
			traceID := msg.Metadata.Get(headerTraceID)
			flowKey := msg.Metadata.Get(headerFlowKey)
			parentStepID := msg.Metadata.Get(headerParentStep)
			if traceID == "" || flowKey == "" {
				err := next(msg)
				if err == nil {
					tracker.Record(handlerName, untracedTrackerKey)
				}
				return err
			}

			parentCtx := choreo.WithTraceState(msg.Context(), choreo.TraceState{
				TraceID:       traceID,
				CurrentStepID: parentStepID,
				FlowKey:       flowKey,
			})

			var err error
			switch handlerName {
			case lateReturnRecordedHandlerName:
				aclCtx, _ := bc.RecordStepCtx(parentCtx, &choreo.Step{
					Kind:         choreo.KindBoundary,
					Name:         "LateReturnRecorded Inbound ACL",
					Contract:     contractLateReturnRecordedV1,
					BoundaryRole: choreo.BoundaryInboundACL,
					Outcome:      choreo.OutcomeSucceeded,
				})
				policyCtx, _ := bc.RecordStepCtx(aclCtx, &choreo.Step{
					Kind:    choreo.KindPolicy,
					Name:    "LateFeePolicy",
					Outcome: choreo.OutcomeSucceeded,
				})
				msg.SetContext(policyCtx)
				err = next(msg)
			case patronLateFeesHandlerName:
				msg.SetContext(parentCtx)
				err = next(msg)
				if err == nil {
					trace.RecordProjectionUpdate(parentCtx, rec, boundedContext, trace.ProjectionStep{
						Name:      "patron_late_fees",
						ReadModel: "lending.patron_late_fees",
						Operation: "upsert",
						Delivery:  "async",
					})
				}
			default:
				err = next(msg)
			}
			if err == nil {
				tracker.Record(handlerName, flowKey)
			}
			return err
		}
	}
}

func resetState(t *testing.T) {
	t.Helper()
	fx.clock.Set(baseClockTime)
	fx.tracker.Reset()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, fx.pool, func(tx pgx.Tx) error {
		// Truncate offsets before the outbox to match the subscriber's lock
		// order and avoid deadlocks with an active forwarder poll.
		if _, err := tx.Exec(ctx, `TRUNCATE TABLE watermill_offsets_lending_outbox`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `TRUNCATE TABLE watermill_outbox`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `TRUNCATE TABLE copies, patron_accounts, copy_catalog, patron_late_fees`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO watermill_offsets_lending_outbox (
				consumer_group, offset_acked, last_processed_transaction_id
			) VALUES ($1, 0, CAST('0' AS xid8))
			ON CONFLICT (consumer_group) DO UPDATE SET
				offset_acked = 0,
				last_processed_transaction_id = CAST('0' AS xid8)`,
			messaging.ForwarderConsumerGroup,
		)
		return err
	})
	if err != nil {
		t.Fatalf("reset state: %v", err)
	}
}

type httpResult struct {
	status int
	body   []byte
}

type registerCopyBody struct {
	CopyID string `json:"copy_id"`
	ISBN   string `json:"isbn"`
	Title  string `json:"title"`
}

type checkoutCopyBody struct {
	LoanID   string `json:"loan_id"`
	PatronID string `json:"patron_id"`
	LoanDays int    `json:"loan_days"`
}

type returnCopyBody struct {
	LoanID   string `json:"loan_id"`
	PatronID string `json:"patron_id"`
}

func doJSON(t *testing.T, method, path, token string, payload any, flowKey string) httpResult {
	t.Helper()
	res, err := sendJSON(method, path, token, payload, flowKey)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return res
}

func sendJSON(method, path, token string, payload any, flowKey string) (httpResult, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return httpResult{}, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, fx.server.URL+path, body)
	if err != nil {
		return httpResult{}, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if flowKey != "" {
		req.Header.Set(flowHeader, flowKey)
	}
	resp, err := fx.server.Client().Do(req)
	if err != nil {
		return httpResult{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return httpResult{}, err
	}
	return httpResult{status: resp.StatusCode, body: raw}, nil
}

func tokenFor(t *testing.T, subject, role string) string {
	t.Helper()
	token, err := deliveryhttp.SignToken(fx.secret, subject, role, fx.clock.Now(), 24*time.Hour)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return token
}

func registerCopy(t *testing.T, copyID, isbn, title, flowKey string) httpResult {
	t.Helper()
	return doJSON(
		t,
		http.MethodPost,
		"/v1/copies",
		tokenFor(t, uuid.NewString(), deliveryhttp.RoleLibrarian),
		registerCopyBody{CopyID: copyID, ISBN: isbn, Title: title},
		flowKey,
	)
}

func mustRegisterCopy(t *testing.T, copyID, isbn, title string) {
	t.Helper()
	res := registerCopy(t, copyID, isbn, title, "")
	if res.status != http.StatusOK {
		t.Fatalf("register copy status %d body %s", res.status, res.body)
	}
}

func checkoutCopy(t *testing.T, copyID, loanID, patronID string, loanDays int, flowKey string) httpResult {
	t.Helper()
	return doJSON(
		t,
		http.MethodPost,
		"/v1/copies/"+copyID+"/checkout",
		tokenFor(t, patronID, deliveryhttp.RolePatron),
		checkoutCopyBody{LoanID: loanID, PatronID: patronID, LoanDays: loanDays},
		flowKey,
	)
}

func mustCheckoutCopy(t *testing.T, copyID, loanID, patronID string, loanDays int) {
	t.Helper()
	res := checkoutCopy(t, copyID, loanID, patronID, loanDays, "")
	if res.status != http.StatusOK {
		t.Fatalf("checkout copy status %d body %s", res.status, res.body)
	}
}

func returnCopy(t *testing.T, copyID, loanID, patronID, flowKey string) httpResult {
	t.Helper()
	return doJSON(
		t,
		http.MethodPost,
		"/v1/copies/"+copyID+"/return",
		tokenFor(t, patronID, deliveryhttp.RolePatron),
		returnCopyBody{LoanID: loanID, PatronID: patronID},
		flowKey,
	)
}

func mustReturnCopySetup(t *testing.T, copyID, loanID, patronID string) {
	t.Helper()
	res := returnCopy(t, copyID, loanID, patronID, "")
	if res.status != http.StatusOK {
		t.Fatalf("setup return status %d body %s", res.status, res.body)
	}
	fx.observer.WaitFor(t, loanID, 1)
}

func fetchCopy(t *testing.T, copyID, token string) (*queriesv1.CopyCatalogEntry, httpResult) {
	t.Helper()
	res := doJSON(t, http.MethodGet, "/v1/copies/"+copyID, token, nil, "")
	if res.status != http.StatusOK {
		return nil, res
	}
	entry := &queriesv1.CopyCatalogEntry{}
	if err := protojson.Unmarshal(res.body, entry); err != nil {
		t.Fatalf("decode copy catalog: %v body=%s", err, res.body)
	}
	return entry, res
}

func fetchPatronLateFees(t *testing.T, patronID, token string) (*queriesv1.PatronLateFeeSummary, httpResult) {
	t.Helper()
	res := doJSON(t, http.MethodGet, "/v1/patrons/"+patronID+"/late-fees", token, nil, "")
	if res.status != http.StatusOK {
		return nil, res
	}
	summary := &queriesv1.PatronLateFeeSummary{}
	if err := protojson.Unmarshal(res.body, summary); err != nil {
		t.Fatalf("decode patron late fees: %v body=%s", err, res.body)
	}
	return summary, res
}

func decodeBodyMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode json body: %v body=%s", err, body)
	}
	return out
}

func formatTime(ts time.Time) string {
	return ts.UTC().Format(time.RFC3339Nano)
}
