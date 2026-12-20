//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/bootstrap"
	consultationdomain "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain"
	consultationcommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/commands"
	triagecommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/commands"
	triageevents "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/events"
	deliveryhttp "github.com/eventsalsa/clinic-queue/services/backend/internal/delivery/http"
)

var (
	testApp      *bootstrap.App
	testHandler  http.Handler
	testRecorder *choreo.Recorder
)

const (
	testKEKID      = "clinic-kek-v1"
	testFlowKeyHdr = "choreo_flow_key"
	testTraceIDHdr = "choreo_trace_id"
	testStepIDHdr  = "choreo_step_id"
)

func TestMain(m *testing.M) {
	code := runTestMain(m)
	os.Exit(code)
}

func runTestMain(m *testing.M) int {
	ctx := context.Background()

	pgContainer, err := postgres.Run(
		ctx,
		"postgres:17",
		postgres.WithDatabase("clinic_queue"),
		postgres.WithUsername("clinic"),
		postgres.WithPassword("clinic"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		return 1
	}
	defer func() {
		if terminateErr := pgContainer.Terminate(context.Background()); terminateErr != nil {
			fmt.Fprintf(os.Stderr, "terminate postgres container: %v\n", terminateErr)
		}
	}()

	databaseURL, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		return 1
	}

	migrationSQL, err := os.ReadFile("../migrations/000001_init.sql")
	if err != nil {
		fmt.Fprintf(os.Stderr, "read migration: %v\n", err)
		return 1
	}
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect postgres: %v\n", err)
		return 1
	}
	if _, err := conn.Exec(ctx, string(migrationSQL)); err != nil {
		_ = conn.Close(ctx)
		fmt.Fprintf(os.Stderr, "apply migration: %v\n", err)
		return 1
	}
	if err := conn.Close(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "close migration connection: %v\n", err)
		return 1
	}

	testRecorder = choreo.NewRecorder()

	actorExtractor := func(ctx context.Context) string {
		principal, ok := deliveryhttp.PrincipalFromContext(ctx)
		if !ok {
			return ""
		}
		return principal.Role
	}
	resolveBC := func(cmd any) string {
		switch cmd.(type) {
		case triagecommands.CheckInPatient, triagecommands.AssessTriage, triagecommands.ErasePatientContact:
			return "triage"
		case consultationdomain.StartConsultation, consultationcommands.HandOverConsultation, consultationcommands.CompleteConsultation:
			return "consultation"
		default:
			return ""
		}
	}

	opts := bootstrap.Options{
		StoreWrapper: func(bc string, raw store.EventStore) store.EventStore {
			return &conditionalEventStore{
				EventStoreWrapper: trace.WrapEventStore(testRecorder, bc, raw),
				raw:               raw,
			}
		},
		InlineProjectionWrapper: func(bc, readModel string, projection cqrspostgres.Projection) cqrspostgres.Projection {
			return &conditionalInlineProjection{
				raw: projection,
				traced: trace.WrapInlineProjection(
					testRecorder,
					bc,
					readModel,
					projection,
					trace.WithProjectionName(readModel),
					trace.WithReadModel(readModel),
					trace.WithOperation("upsert"),
				),
			}
		},
		ReactorWrapper: func(bc string, reactor consumer.Reactor) consumer.Reactor {
			return &conditionalReactor{
				raw:    reactor,
				traced: trace.WrapReactor(testRecorder, bc, reactor, trace.WithReactorAsRelay()),
				rec:    testRecorder,
			}
		},
		ExtraCommandMiddleware: []command.Middleware{
			newConditionalCommandMiddleware(testRecorder, resolveBC, actorExtractor),
		},
		PublisherWrapper: func(raw message.Publisher) message.Publisher {
			return &tracePublisher{rec: testRecorder, inner: raw}
		},
		SubscriberWrapper: func(raw message.Subscriber) message.Subscriber {
			return &traceSubscriber{rec: testRecorder, inner: raw}
		},
	}

	app, err := bootstrap.New(ctx, bootstrap.Config{
		DatabaseURL: databaseURL,
		LocalKEK:    bytes.Repeat([]byte{0x42}, 32),
		KEKID:       testKEKID,
	}, bootstrap.WithOptions(opts))
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap app: %v\n", err)
		return 1
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	if err := app.Start(runCtx); err != nil {
		_ = app.Close()
		fmt.Fprintf(os.Stderr, "start app: %v\n", err)
		return 1
	}

	testApp = app
	testHandler = deliveryhttp.NewServer(app.CommandBus, app.QueryBus)

	code := m.Run()

	if err := app.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close app: %v\n", err)
		if code == 0 {
			code = 1
		}
	}

	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if err := testRecorder.WriteSnapshotOrRaw(out, choreo.WithScrubKeys("commandId")); err != nil {
			fmt.Fprintf(os.Stderr, "write trace snapshot: %v\n", err)
			if code == 0 {
				code = 1
			}
		}
	}

	return code
}

func newConditionalCommandMiddleware(
	rec *choreo.Recorder,
	resolveBC func(any) string,
	actorExtractor func(context.Context) string,
) command.Middleware {
	base := trace.RoutedCommandMiddleware(rec, resolveBC, trace.WithActorExtractor(actorExtractor))
	return func(next command.UntypedFunc) command.UntypedFunc {
		traced := base(next)
		return func(ctx context.Context, cmd any) error {
			if strings.TrimSpace(choreo.FlowKeyFromContext(ctx)) == "" {
				return next(ctx, cmd)
			}
			return traced(ctx, cmd)
		}
	}
}

// conditionalEventStore records store events only for traced (flow-keyed) requests.
type conditionalEventStore struct {
	*trace.EventStoreWrapper
	raw store.EventStore
}

func (s *conditionalEventStore) Append(
	ctx context.Context,
	tx pgx.Tx,
	expectedVersion store.ExpectedVersion,
	events []store.Event,
) (store.AppendResult, error) {
	if strings.TrimSpace(choreo.FlowKeyFromContext(ctx)) == "" {
		return s.raw.Append(ctx, tx, expectedVersion, events)
	}
	return s.EventStoreWrapper.Append(ctx, tx, expectedVersion, events)
}

// conditionalInlineProjection records projection spans only for traced requests.
type conditionalInlineProjection struct {
	raw    cqrspostgres.Projection
	traced cqrspostgres.Projection
}

func (p *conditionalInlineProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if strings.TrimSpace(choreo.FlowKeyFromContext(ctx)) == "" {
		return p.raw.Handle(ctx, tx, event)
	}
	return p.traced.Handle(ctx, tx, event)
}

// conditionalReactor wraps relay reactor tracing only when the persisted event carries a flow key.
type conditionalReactor struct {
	raw    consumer.Reactor
	traced consumer.Reactor
	rec    *choreo.Recorder
}

func (r *conditionalReactor) Name() string {
	return r.raw.Name()
}

func (r *conditionalReactor) React(ctx context.Context, event store.PersistedEvent) error {
	hydrated := trace.ForEvent(ctx, r.rec, event)
	if strings.TrimSpace(choreo.FlowKeyFromContext(hydrated)) == "" {
		return r.raw.React(ctx, event)
	}
	return r.traced.React(ctx, event)
}

type tracePublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracePublisher) Publish(topic string, messages ...*message.Message) error {
	if topic != triageevents.TopicPatientTriagedV1 {
		return p.inner.Publish(topic, messages...)
	}

	for _, msg := range messages {
		if strings.TrimSpace(choreo.FlowKeyFromContext(msg.Context())) == "" {
			if err := p.inner.Publish(topic, msg); err != nil {
				return err
			}
			continue
		}
		err := p.rec.BoundedContext("triage").RunInStep(msg.Context(), &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Name:         "PatientTriaged Outbound ACL",
			Contract:     triageevents.TopicPatientTriagedV1,
			Mapping:      fmt.Sprintf("domain.PatientTriaged -> %s", triageevents.TopicPatientTriagedV1),
		}, func(outCtx context.Context) error {
			return p.rec.BoundedContext("triage").RunInStep(outCtx, &choreo.Step{
				Kind:         choreo.KindBoundary,
				BoundaryRole: choreo.BoundaryIntegrationEvent,
				Name:         "PatientTriaged v1",
				Contract:     triageevents.TopicPatientTriagedV1,
				Mapping:      "Published integration contract",
			}, func(integrationCtx context.Context) error {
				state, _ := choreo.TraceStateFromContext(integrationCtx)
				msg.Metadata.Set(testTraceIDHdr, state.TraceID)
				msg.Metadata.Set(testStepIDHdr, state.CurrentStepID)
				msg.Metadata.Set(testFlowKeyHdr, state.FlowKey)
				msg.SetContext(integrationCtx)
				return p.inner.Publish(topic, msg)
			})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *tracePublisher) Close() error {
	return p.inner.Close()
}

type traceSubscriber struct {
	rec   *choreo.Recorder
	inner message.Subscriber
}

func (s *traceSubscriber) Subscribe(ctx context.Context, topic string) (<-chan *message.Message, error) {
	messages, err := s.inner.Subscribe(ctx, topic)
	if err != nil {
		return nil, err
	}
	if topic != triageevents.TopicPatientTriagedV1 {
		return messages, nil
	}

	out := make(chan *message.Message)
	go func() {
		defer close(out)
		for msg := range messages {
			stepID := msg.Metadata.Get(testStepIDHdr)
			if stepID != "" {
				stateCtx := choreo.WithTraceState(msg.Context(), choreo.TraceState{
					TraceID:       msg.Metadata.Get(testTraceIDHdr),
					CurrentStepID: stepID,
					FlowKey:       msg.Metadata.Get(testFlowKeyHdr),
				})
				inboundCtx, _ := s.rec.BoundedContext("consultation").RecordStepCtx(stateCtx, &choreo.Step{
					Kind:         choreo.KindBoundary,
					BoundaryRole: choreo.BoundaryInboundACL,
					Name:         "PatientTriaged Inbound ACL",
					Contract:     triageevents.TopicPatientTriagedV1,
				})
				policyCtx, _ := s.rec.BoundedContext("consultation").RecordStepCtx(inboundCtx, &choreo.Step{
					Kind: choreo.KindPolicy,
					Name: "TriagedPatientPolicy",
				})
				msg.SetContext(policyCtx)
			}
			out <- msg
		}
	}()
	return out, nil
}

func (s *traceSubscriber) Close() error {
	return s.inner.Close()
}

type requestSpec struct {
	method  string
	path    string
	body    any
	role    string
	actor   string
	flowKey string
}

func doRequest(t *testing.T, spec requestSpec) *httptest.ResponseRecorder {
	t.Helper()

	var bodyBytes []byte
	if spec.body != nil {
		switch b := spec.body.(type) {
		case string:
			bodyBytes = []byte(b)
		default:
			encoded, err := json.Marshal(spec.body)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			bodyBytes = encoded
		}
	}

	return performRequest(spec, bodyBytes)
}

func performRequest(spec requestSpec, bodyBytes []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(spec.method, spec.path, bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	if spec.role != "" {
		req.Header.Set("X-Clinic-Role", spec.role)
	}
	if spec.actor != "" {
		req.Header.Set("X-Clinic-Actor", spec.actor)
	}
	ctx := context.Background()
	if spec.flowKey != "" {
		ctx = choreo.WithFlowKey(ctx, spec.flowKey)
	}
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	testHandler.ServeHTTP(rec, req)
	return rec
}

func countStreamEvents(t *testing.T, streamType, streamID string) int {
	t.Helper()
	var count int
	err := testApp.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM events WHERE stream_type = $1 AND stream_id = $2`,
		streamType, streamID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count stream events: %v", err)
	}
	return count
}

var uniqueIDCounter int64

func newID(t *testing.T, prefix string) string {
	t.Helper()
	return fmt.Sprintf("%s-%d", prefix, atomic.AddInt64(&uniqueIDCounter, 1))
}
