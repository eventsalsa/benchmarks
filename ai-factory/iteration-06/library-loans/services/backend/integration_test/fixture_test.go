//go:build integration

package integrationtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"
	choreotrace "eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/bootstrap"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	lendingpersistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/subscribers"
	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
	httpdelivery "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

const (
	testBearerToken = "library-loans-integration-token"
	testFlowHeader  = "X-Choreo-Flow-Key"
	traceStateKey   = "x-choreo-trace-state"
)

type testEnv struct {
	app        *bootstrap.App
	server     *httptest.Server
	rec        *choreo.Recorder
	dlqCh      chan *message.Message
	httpClient *http.Client
}

type traceBufferKey struct{}

type bufferedTraceEvent struct {
	StepID      string
	Name        string
	Topic       string
	DisplayName string
}

type traceBuffer struct {
	parentState choreo.TraceState
	events      []bufferedTraceEvent
}

func (b *traceBuffer) reset(parentState choreo.TraceState) {
	b.parentState = parentState
	b.events = b.events[:0]
}

var env *testEnv

func TestMain(m *testing.M) {
	code, err := runTestMain(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

func runTestMain(m *testing.M) (int, error) {
	ctx := context.Background()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	var container *postgres.PostgresContainer
	if dsn == "" {
		started, err := postgres.Run(
			ctx,
			"postgres:16-alpine",
			postgres.WithDatabase("library_loans"),
			postgres.WithUsername("postgres"),
			postgres.WithPassword("postgres"),
			postgres.BasicWaitStrategies(),
		)
		if err != nil {
			return 1, fmt.Errorf("start postgres container: %w", err)
		}
		container = started
		defer func() {
			_ = testcontainers.TerminateContainer(container)
		}()
		dsn, err = container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			return 1, fmt.Errorf("postgres connection string: %w", err)
		}
	}

	rec := choreo.NewRecorder()
	dlqCh := make(chan *message.Message, 16)
	app, err := bootstrap.New(
		ctx,
		bootstrap.Config{DSN: dsn},
		bootstrap.WithCommandMiddleware(testTraceCommandMiddleware(rec)),
		bootstrap.WithOutboxWriterDecorator(func(inner lendingpersistence.OutboxWriter) lendingpersistence.OutboxWriter {
			return &tracedOutboxWriter{inner: inner}
		}),
		bootstrap.WithReservationsViewStoreDecorator(func(inner subscribers.ReservationsViewStore) subscribers.ReservationsViewStore {
			return &tracedReservationsViewStore{inner: inner, rec: rec}
		}),
		bootstrap.WithHandlerWrapper(testTraceHandlerWrapper(rec)),
		bootstrap.WithDLQHandler(func(msg *message.Message) error {
			select {
			case dlqCh <- msg.Copy():
			default:
			}
			return nil
		}),
	)
	if err != nil {
		return 1, fmt.Errorf("bootstrap app: %w", err)
	}
	if err := app.Start(ctx); err != nil {
		_ = app.Close()
		return 1, fmt.Errorf("start app: %w", err)
	}

	handler := httpdelivery.NewRouter(
		app.CommandBus(),
		app.QueryBus(),
		httpdelivery.Config{BearerToken: testBearerToken},
	)
	handler = flowKeyHTTPMiddleware(handler)
	server := httptest.NewServer(handler)

	env = &testEnv{
		app:    app,
		server: server,
		rec:    rec,
		dlqCh:  dlqCh,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 20,
			},
		},
	}

	code := m.Run()

	server.Close()
	_ = app.Close()

	if out := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); out != "" {
		if writeErr := rec.WriteSnapshotOrRaw(out); writeErr != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", writeErr)
			if code == 0 {
				code = 1
			}
		}
	}
	return code, nil
}

func flowKeyHTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := strings.TrimSpace(r.Header.Get(testFlowHeader)); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		next.ServeHTTP(w, r)
	})
}

func testTraceCommandMiddleware(rec *choreo.Recorder) command.Middleware {
	traced := choreotrace.CommandMiddleware(
		rec,
		"lending",
		choreotrace.WithActorExtractor(func(ctx context.Context) string {
			actor, ok := httpdelivery.ActorFromContext(ctx)
			if !ok {
				return ""
			}
			switch actor.Role {
			case httpdelivery.RoleLibrarian:
				return "Librarian"
			case httpdelivery.RolePatron:
				return "Patron"
			default:
				return ""
			}
		}),
	)
	return func(next command.UntypedFunc) command.UntypedFunc {
		withTrace := traced(next)
		return func(ctx context.Context, cmd any) error {
			if choreo.FlowKeyFromContext(ctx) == "" {
				return next(ctx, cmd)
			}
			buf := &traceBuffer{}
			ctx = context.WithValue(ctx, traceBufferKey{}, buf)
			if err := withTrace(ctx, cmd); err != nil {
				return err
			}
			flushTraceBuffer(rec, buf)
			return nil
		}
	}
}

type tracedOutboxWriter struct {
	inner lendingpersistence.OutboxWriter
}

func (w *tracedOutboxWriter) Enqueue(
	ctx context.Context,
	tx pgx.Tx,
	aggregate domain.Copy,
	events []domain.Event,
) error {
	if choreo.FlowKeyFromContext(ctx) == "" {
		return w.inner.Enqueue(ctx, tx, aggregate, events)
	}
	buf := traceBufferFromContext(ctx)
	if buf == nil {
		return fmt.Errorf("missing trace buffer for outbox write")
	}
	parentState, hasState := choreo.TraceStateFromContext(ctx)
	if !hasState || parentState.CurrentStepID == "" {
		return fmt.Errorf("missing trace state for outbox write")
	}
	buf.reset(parentState)
	for _, event := range events {
		eventName := event.EventName()
		topic, displayName, ok := integrationContractFor(eventName)
		if !ok {
			return fmt.Errorf("unknown domain event %q", eventName)
		}
		eventStepID := uuid.NewString()
		eventState := choreo.TraceState{
			TraceID:       parentState.TraceID,
			CurrentStepID: eventStepID,
			FlowKey:       parentState.FlowKey,
		}
		rawState, err := json.Marshal(eventState)
		if err != nil {
			return err
		}
		innerCtx := messaging.WithMessageMetadata(ctx, map[string]string{traceStateKey: string(rawState)})
		if err := w.inner.Enqueue(innerCtx, tx, aggregate, []domain.Event{event}); err != nil {
			return err
		}
		buf.events = append(buf.events, bufferedTraceEvent{
			StepID:      eventStepID,
			Name:        eventName,
			Topic:       topic,
			DisplayName: displayName,
		})
	}
	return nil
}

func traceBufferFromContext(ctx context.Context) *traceBuffer {
	buf, _ := ctx.Value(traceBufferKey{}).(*traceBuffer)
	return buf
}

func flushTraceBuffer(rec *choreo.Recorder, buf *traceBuffer) {
	if buf == nil || len(buf.events) == 0 {
		return
	}
	baseCtx := choreo.WithTraceState(context.Background(), buf.parentState)
	bc := rec.BoundedContext("lending")
	for _, event := range buf.events {
		eventCtx, _ := bc.RecordStepCtx(baseCtx, &choreo.Step{
			StepID: event.StepID,
			Kind:   choreo.KindEvent,
			Name:   event.Name,
		})
		aclCtx, _ := bc.RecordStepCtx(eventCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         event.Name + " Outbound ACL",
			Contract:     event.Topic,
			Mapping:      fmt.Sprintf("domain.%s -> %s", event.Name, event.Topic),
			BoundaryRole: choreo.BoundaryOutboundACL,
		})
		bc.RecordStepCtx(aclCtx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			Name:         event.DisplayName,
			Contract:     event.Topic,
			Mapping:      "Published integration contract",
			BoundaryRole: choreo.BoundaryIntegrationEvent,
		})
	}
}

func integrationContractFor(eventName string) (topic, displayName string, ok bool) {
	switch eventName {
	case "CopyRegistered":
		return publicevents.TopicCopyRegistered, "Copy Registered v1", true
	case "CopyCheckedOut":
		return publicevents.TopicCopyCheckedOut, "Copy Checked Out v1", true
	case "LoanReturned":
		return publicevents.TopicLoanReturned, "Loan Returned v1", true
	case "LateFeeAssessed":
		return publicevents.TopicLateFeeAssessed, "Late Fee Assessed v1", true
	case "CopyReserved":
		return publicevents.TopicCopyReserved, "Copy Reserved v1", true
	case "ReservationCancelled":
		return publicevents.TopicReservationCancelled, "Reservation Cancelled v1", true
	case "ReservationReady":
		return publicevents.TopicReservationReady, "Reservation Ready v1", true
	default:
		return "", "", false
	}
}

type tracedReservationsViewStore struct {
	inner subscribers.ReservationsViewStore
	rec   *choreo.Recorder
}

var _ subscribers.ReservationsViewStore = (*tracedReservationsViewStore)(nil)

func (s *tracedReservationsViewStore) ApplyCopyReserved(
	ctx context.Context,
	event *publicevents.CopyReserved,
	aggregateVersion int64,
) error {
	if err := s.inner.ApplyCopyReserved(ctx, event, aggregateVersion); err != nil {
		return err
	}
	recordReservationsProjection(ctx, s.rec)
	return nil
}

func (s *tracedReservationsViewStore) ApplyReservationReady(
	ctx context.Context,
	event *publicevents.ReservationReady,
	aggregateVersion int64,
) error {
	if err := s.inner.ApplyReservationReady(ctx, event, aggregateVersion); err != nil {
		return err
	}
	recordReservationsProjection(ctx, s.rec)
	return nil
}

func (s *tracedReservationsViewStore) ApplyReservationCancelled(
	ctx context.Context,
	event *publicevents.ReservationCancelled,
	aggregateVersion int64,
) error {
	if err := s.inner.ApplyReservationCancelled(ctx, event, aggregateVersion); err != nil {
		return err
	}
	recordReservationsProjection(ctx, s.rec)
	return nil
}

func recordReservationsProjection(ctx context.Context, rec *choreo.Recorder) {
	state, ok := choreo.TraceStateFromContext(ctx)
	if !ok || state.CurrentStepID == "" {
		return
	}
	choreotrace.RecordProjectionUpdate(ctx, rec, "lending", choreotrace.ProjectionStep{
		Name:      "reservations_view",
		ReadModel: "lending.reservations_view",
		Operation: "upsert",
		Delivery:  choreo.DeliveryAsync,
	})
}

func testTraceHandlerWrapper(rec *choreo.Recorder) messaging.HandlerWrapper {
	return func(handlerName, _ string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
		step, recordStep := projectionStepFor(handlerName)
		return func(msg *message.Message) error {
			raw := msg.Metadata.Get(traceStateKey)
			if raw == "" {
				return next(msg)
			}
			var state choreo.TraceState
			if err := json.Unmarshal([]byte(raw), &state); err != nil {
				return next(msg)
			}
			ctx := choreo.WithTraceState(msg.Context(), state)
			msg.SetContext(ctx)
			if err := next(msg); err != nil {
				return err
			}
			if recordStep {
				choreotrace.RecordProjectionUpdate(ctx, rec, "lending", step)
			}
			return nil
		}
	}
}

func projectionStepFor(handlerName string) (choreotrace.ProjectionStep, bool) {
	switch {
	case strings.HasPrefix(handlerName, "catalog_views"):
		return choreotrace.ProjectionStep{
			Name:      "catalog_views",
			ReadModel: "lending.catalog_views",
			Operation: "upsert",
			Delivery:  choreo.DeliveryAsync,
		}, true
	case strings.HasPrefix(handlerName, "late_fees"):
		return choreotrace.ProjectionStep{
			Name:      "late_fees",
			ReadModel: "lending.late_fees",
			Operation: "upsert",
			Delivery:  choreo.DeliveryAsync,
		}, true
	default:
		return choreotrace.ProjectionStep{}, false
	}
}

func resetDB(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	pool := env.app.Pool()

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(
			ctx,
			`SELECT table_name FROM information_schema.tables
			 WHERE table_schema = 'lending' AND table_name LIKE 'watermill_offsets_%'
			 ORDER BY table_name`,
		)
		if err != nil {
			return fmt.Errorf("list offsets tables: %w", err)
		}
		var offsetsTables []string
		for rows.Next() {
			var name string
			if scanErr := rows.Scan(&name); scanErr != nil {
				rows.Close()
				return fmt.Errorf("scan offsets table: %w", scanErr)
			}
			offsetsTables = append(offsetsTables, name)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate offsets tables: %w", err)
		}

		for _, name := range offsetsTables {
			ident := pgx.Identifier{"lending", name}.Sanitize()
			if _, err := tx.Exec(ctx, "TRUNCATE TABLE "+ident); err != nil {
				return fmt.Errorf("truncate offsets table %s: %w", name, err)
			}
			if _, err := tx.Exec(
				ctx,
				"INSERT INTO "+ident+" (consumer_group, offset_acked, last_processed_transaction_id) VALUES ($1, 0, '0') ON CONFLICT (consumer_group) DO NOTHING",
				messaging.OutboxConsumerGroup,
			); err != nil {
				return fmt.Errorf("reseed offsets table %s: %w", name, err)
			}
		}

		if _, err := tx.Exec(
			ctx,
			`TRUNCATE TABLE lending.watermill_outbox, lending.reservations, lending.loans, lending.copies, lending.catalog_cancelled_reservations, lending.catalog_views, lending.late_fees, lending.reservations_view RESTART IDENTITY`,
		); err != nil {
			return fmt.Errorf("truncate domain tables: %w", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

func doRequest(
	t *testing.T,
	method string,
	path string,
	bearer string,
	role string,
	actorID string,
	flowKey string,
	body any,
) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	ctx := context.Background()
	if flowKey != "" {
		ctx = choreo.WithFlowKey(ctx, flowKey)
	}
	req, err := http.NewRequestWithContext(ctx, method, env.server.URL+path, reader)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if role != "" {
		req.Header.Set(httpdelivery.HeaderActorRole, role)
	}
	if actorID != "" {
		req.Header.Set(httpdelivery.HeaderActorID, actorID)
	}
	if flowKey != "" {
		req.Header.Set(testFlowHeader, flowKey)
	}
	resp, err := env.httpClient.Do(req)
	if err != nil {
		t.Fatalf("http request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp, payload
}

func authedRequest(
	t *testing.T,
	method string,
	path string,
	role string,
	actorID string,
	flowKey string,
	body any,
) (*http.Response, []byte) {
	t.Helper()
	return doRequest(t, method, path, testBearerToken, role, actorID, flowKey, body)
}

func expectStatus(t *testing.T, resp *http.Response, body []byte, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("expected status %d, got %d (body: %s)", want, resp.StatusCode, string(body))
	}
}

func newDLQProbeMessage() *message.Message {
	return message.NewMessage(uuid.NewString(), []byte("{not-a-valid-protobuf"))
}
