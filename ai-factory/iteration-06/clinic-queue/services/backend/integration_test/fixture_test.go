//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"clinicqueue/internal/bootstrap"
	consultationdomain "clinicqueue/internal/component/consultation/domain"
	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionevents "clinicqueue/internal/component/reception/public/events"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
	deliveryhttp "clinicqueue/internal/delivery/http"
	"clinicqueue/migrations"
)

const (
	receptionistToken   = "test-receptionist-token"
	clinicianToken      = "test-clinician-token"
	observerToken       = "test-observer-token"
	privacyOfficerToken = "test-privacy-officer-token"

	testFlowKeyHeader    = "X-Test-Flow-Key"
	testTraceIDHeader    = "X-Test-Trace-ID"
	testParentStepHeader = "X-Test-Parent-Step"
)

var (
	testDatabaseURL string
	fixturePool     *pgxpool.Pool
	sharedRecorder  *choreo.Recorder
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	container, err := tcpostgres.Run(
		ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("clinic_queue"),
		tcpostgres.WithUsername("clinic"),
		tcpostgres.WithPassword("clinic"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	testDatabaseURL = connStr
	if err := applyMigrations(ctx, connStr); err != nil {
		fmt.Fprintf(os.Stderr, "apply migrations: %v\n", err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	poolCfg := bootstrap.DefaultConfig()
	poolCfg.DatabaseURL = connStr
	poolCfg.MaxConns = 24
	fixturePool, err = bootstrap.NewPool(ctx, poolCfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixture pool: %v\n", err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	sharedRecorder = choreo.NewRecorder()

	code := m.Run()

	if out := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); out != "" {
		if err := sharedRecorder.WriteSnapshotOrRaw(out); err != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", err)
			if code == 0 {
				code = 1
			}
		}
	}
	if fixturePool != nil {
		fixturePool.Close()
	}
	termCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	_ = container.Terminate(termCtx)
	cancel()
	os.Exit(code)
}

func applyMigrations(ctx context.Context, connStr string) error {
	cfg, err := pgx.ParseConfig(connStr)
	if err != nil {
		return err
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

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
			return readErr
		}
		if _, execErr := conn.Exec(ctx, string(content)); execErr != nil {
			return fmt.Errorf("%s: %w", name, execErr)
		}
	}
	return nil
}

const resetDatabaseSQL = `
TRUNCATE TABLE
	reception.events,
	reception.stream_heads,
	reception.snapshots,
	reception.consumer_instances,
	reception.consumer_assignments,
	reception.consumer_checkpoints,
	reception.consumer_leader_leases,
	reception.patients,
	reception.clinic_queue_entries,
	reception.kiosk_sessions,
	consultation.events,
	consultation.stream_heads,
	consultation.snapshots,
	consultation.consumer_instances,
	consultation.consumer_assignments,
	consultation.consumer_checkpoints,
	consultation.consumer_leader_leases,
	consultation.consultations,
	infrastructure.encryption_keys,
	infrastructure.encryption_keys_tombstones
RESTART IDENTITY CASCADE
`

func resetDB(t *testing.T, ctx context.Context) {
	t.Helper()
	if _, err := fixturePool.Exec(ctx, resetDatabaseSQL); err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

func testRuntimeConfig() bootstrap.Config {
	cfg := bootstrap.DefaultConfig()
	cfg.DatabaseURL = testDatabaseURL
	cfg.MaxConns = 24
	cfg.KEKID = "test-kek"
	cfg.KEKKey = bytes.Repeat([]byte{0x31}, 32)
	cfg.HMACSecret = bytes.Repeat([]byte{0x42}, 32)
	return cfg
}

func testAuthConfig() deliveryhttp.AuthConfig {
	return deliveryhttp.AuthConfig{
		Tokens: map[string]deliveryhttp.Identity{
			receptionistToken:   {Actor: "Receptionist", Role: deliveryhttp.RoleReceptionist},
			clinicianToken:      {Actor: "Clinician", Role: deliveryhttp.RoleClinician},
			observerToken:       {Actor: "Observer", Role: "Observer"},
			privacyOfficerToken: {Actor: "PrivacyOfficer", Role: deliveryhttp.RolePrivacyOfficer},
		},
	}
}

type testEnv struct {
	t      *testing.T
	rt     *bootstrap.Runtime
	server *httptest.Server
	rec    *choreo.Recorder
	traced bool
}

func newTestEnv(t *testing.T, traced bool) *testEnv {
	t.Helper()
	ctx := context.Background()
	resetDB(t, ctx)

	rec := sharedRecorder
	if !traced {
		rec = choreo.NewRecorder()
	}
	opts := bootstrap.Options{
		Config: testRuntimeConfig(),
		CommandMiddlewares: []command.Middleware{
			trace.RoutedCommandMiddleware(
				rec,
				resolveCommandBC,
				trace.WithActorExtractor(deliveryhttp.ActorFromContext),
			),
		},
		WrapEventStore: func(bc string, inner store.EventStore) store.EventStore {
			return trace.WrapEventStore(rec, bc, inner)
		},
		WrapInlineProjection: func(bc string, inner cqrspostgres.Projection) cqrspostgres.Projection {
			name := "inline_projection"
			if named, ok := inner.(interface{ Name() string }); ok && named.Name() != "" {
				name = named.Name()
			}
			return trace.WrapInlineProjection(rec, bc, bc+"."+name, inner)
		},
		WrapReactor: func(bc string, inner consumer.Reactor) consumer.Reactor {
			return trace.WrapReactor(rec, bc, inner, trace.WithReactorAsRelay())
		},
		WrapWatermillPublisher: func(inner message.Publisher) message.Publisher {
			return &tracingPublisher{rec: rec, inner: inner}
		},
		WrapSubscriberHandler: tracingSubscriberWrapper(rec),
	}

	rt, err := bootstrap.NewRuntime(ctx, opts)
	if err != nil {
		t.Fatalf("new runtime: %v", err)
	}
	t.Cleanup(rt.Close)
	startCtx, cancelStart := context.WithTimeout(ctx, 30*time.Second)
	defer cancelStart()
	if err := rt.Start(startCtx); err != nil {
		t.Fatalf("start runtime: %v", err)
	}

	handler := deliveryhttp.NewRouter(deliveryhttp.RouterConfig{
		CommandBus:  rt.CommandBus(),
		QueryBus:    rt.QueryBus(),
		Auth:        testAuthConfig(),
		Middlewares: []deliveryhttp.Middleware{flowKeyMiddleware},
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &testEnv{t: t, rt: rt, server: server, rec: rec, traced: traced}
}

func flowKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := strings.TrimSpace(r.Header.Get(testFlowKeyHeader)); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		next.ServeHTTP(w, r)
	})
}

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case *receptioncommands.RegisterPatient,
		*receptioncommands.CheckInPatient,
		*receptioncommands.CallNextPatient,
		*receptioncommands.ErasePatient,
		*receptioncommands.IssueKioskToken,
		*receptioncommands.RevokeKioskToken:
		return "reception"
	case *consultationcommands.RecordClinicalNotes,
		consultationdomain.OpenConsultation,
		*consultationdomain.OpenConsultation:
		return "consultation"
	default:
		return ""
	}
}

type tracingPublisher struct {
	rec   *choreo.Recorder
	inner message.Publisher
}

func (p *tracingPublisher) Close() error {
	return p.inner.Close()
}

func (p *tracingPublisher) Publish(topic string, msgs ...*message.Message) error {
	if topic != receptionevents.PatientCalledV1Topic {
		return p.inner.Publish(topic, msgs...)
	}
	for _, msg := range msgs {
		ctx := msg.Context()
		state, active := choreo.TraceStateFromContext(ctx)
		if !active || (state.TraceID == "" && state.FlowKey == "") {
			continue
		}
		bc := p.rec.BoundedContext("reception")
		err := bc.RunInStep(ctx, &choreo.Step{
			Kind:         choreo.KindBoundary,
			BoundaryRole: choreo.BoundaryOutboundACL,
			Name:         "PatientCalled Outbound ACL",
			Contract:     topic,
			Mapping:      "domain.PatientCalled -> " + topic,
		}, func(outCtx context.Context) error {
			inCtx, integrationID := bc.RecordStepCtx(outCtx, &choreo.Step{
				Kind:         choreo.KindBoundary,
				BoundaryRole: choreo.BoundaryIntegrationEvent,
				Name:         "PatientCalled v1",
				Contract:     topic,
				Mapping:      "Published integration contract",
			})
			inState, _ := choreo.TraceStateFromContext(inCtx)
			msg.Metadata.Set(testTraceIDHeader, inState.TraceID)
			msg.Metadata.Set(testFlowKeyHeader, inState.FlowKey)
			msg.Metadata.Set(testParentStepHeader, integrationID)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return p.inner.Publish(topic, msgs...)
}

func tracingSubscriberWrapper(
	rec *choreo.Recorder,
) func(bc, name string, inner func(*message.Message) error) func(*message.Message) error {
	return func(bc, name string, inner func(*message.Message) error) func(*message.Message) error {
		return func(msg *message.Message) error {
			if bc != "consultation" || name != "ConsultationPatientCalledSubscriber" {
				return inner(msg)
			}
			traceID := msg.Metadata.Get(testTraceIDHeader)
			flowKey := msg.Metadata.Get(testFlowKeyHeader)
			parentID := msg.Metadata.Get(testParentStepHeader)
			if traceID == "" && flowKey == "" && parentID == "" {
				return inner(msg)
			}
			baseCtx := choreo.WithTraceState(msg.Context(), choreo.TraceState{
				TraceID:       traceID,
				CurrentStepID: parentID,
				FlowKey:       flowKey,
			})
			bcHandle := rec.BoundedContext(bc)
			return bcHandle.RunInStep(baseCtx, &choreo.Step{
				Kind:         choreo.KindBoundary,
				BoundaryRole: choreo.BoundaryInboundACL,
				Name:         "PatientCalled Inbound ACL",
				Contract:     receptionevents.PatientCalledV1Topic,
				Mapping:      receptionevents.PatientCalledV1Topic + " -> consultation.PatientCalledPolicy",
			}, func(inCtx context.Context) error {
				return bcHandle.RunInStep(inCtx, &choreo.Step{
					Kind: choreo.KindPolicy,
					Name: "PatientCalledPolicy",
				}, func(polCtx context.Context) error {
					msg.SetContext(polCtx)
					return inner(msg)
				})
			})
		}
	}
}

func (e *testEnv) doJSON(
	t *testing.T,
	method, path, token, flowKey string,
	body proto.Message,
) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if flowKey != "" {
		req.Header.Set(testFlowKeyHeader, flowKey)
	}
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

func requireStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		t.Fatalf("status = %d, want %d, body=%s", resp.StatusCode, want, string(body))
	}
}

func discardBody(resp *http.Response) {
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

func decodeProtoJSON(t *testing.T, resp *http.Response, msg proto.Message) {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if err := protojson.Unmarshal(raw, msg); err != nil {
		t.Fatalf("unmarshal response %s: %v", string(raw), err)
	}
}

func (e *testEnv) getPatientByID(t *testing.T, patientID string) *receptionqueries.Patient {
	t.Helper()
	resp := e.doJSON(t, http.MethodGet, "/v1/reception/patients/"+patientID, receptionistToken, "", nil)
	requireStatus(t, resp, http.StatusOK)
	var out receptionqueries.GetPatientByIDResponse
	decodeProtoJSON(t, resp, &out)
	return out.GetPatient()
}

func assertNoPlaintext(t *testing.T, payload []byte, needles ...string) {
	t.Helper()
	text := string(payload)
	for _, needle := range needles {
		if needle != "" && strings.Contains(text, needle) {
			t.Fatalf("encrypted payload leaked plaintext %q", needle)
		}
	}
}

func (e *testEnv) waitForConsultation(
	t *testing.T,
	consultationID string,
	wantStatus string,
) *consultationqueries.Consultation {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp := e.doJSON(
			t,
			http.MethodGet,
			"/v1/consultations/"+consultationID,
			clinicianToken,
			"",
			nil,
		)
		if resp.StatusCode == http.StatusOK {
			var out consultationqueries.GetConsultationResponse
			decodeProtoJSON(t, resp, &out)
			if out.GetConsultation().GetStatus() == wantStatus {
				return out.GetConsultation()
			}
			time.Sleep(25 * time.Millisecond)
			continue
		}
		discardBody(resp)
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for consultation %s status %q", consultationID, wantStatus)
	return nil
}
