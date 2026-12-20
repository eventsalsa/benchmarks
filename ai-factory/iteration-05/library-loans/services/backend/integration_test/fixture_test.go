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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/bootstrap"
	lendingmessaging "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/messaging"
	queriesv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

const (
	headerActorRole   = "X-Actor-Role"
	headerActorID     = "X-Actor-Id"
	headerTestFlowKey = "X-Test-Flow-Key"
)

var (
	testPool              *pgxpool.Pool
	tracedApp             *bootstrap.App
	tracedServer          *httptest.Server
	untracedApp           *bootstrap.App
	untracedServer        *httptest.Server
	traceRec              *choreo.Recorder
	traceState            *traceHarness
	untracedHandlerCalls  atomic.Int64
	untracedHandlerDone   atomic.Int64
	untracedHandlerFailed atomic.Int64
	testHTTPClient        = &http.Client{Timeout: 10 * time.Second}
)

func TestMain(m *testing.M) {
	code, err := runMain(m)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "integration setup failed: %v\n", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func runMain(m *testing.M) (int, error) {
	startupCtx, startupCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer startupCancel()

	container, err := postgres.Run(startupCtx, "postgres:16-alpine", postgres.BasicWaitStrategies())
	if err != nil {
		return 1, fmt.Errorf("start postgres container: %w", err)
	}
	defer func() {
		termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer termCancel()
		_ = container.Terminate(termCtx)
	}()

	dsn, err := container.ConnectionString(startupCtx, "sslmode=disable")
	if err != nil {
		return 1, fmt.Errorf("postgres connection string: %w", err)
	}
	pool, err := bootstrap.OpenPool(startupCtx, dsn, 16)
	if err != nil {
		return 1, fmt.Errorf("open test pool: %w", err)
	}
	testPool = pool
	defer pool.Close()

	if err := bootstrap.RunMigrations(startupCtx, pool); err != nil {
		return 1, fmt.Errorf("run migrations: %w", err)
	}

	if err := startApps(); err != nil {
		closeApps()
		return 1, err
	}

	code := m.Run()
	closeApps()

	if out := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); out != "" {
		if err := traceRec.WriteSnapshotOrRaw(out, choreo.WithScrubKeys("commandId")); err != nil {
			return 1, fmt.Errorf("write trace snapshot: %w", err)
		}
	}
	return code, nil
}

func startApps() error {
	runCtx := context.Background()
	traceRec = choreo.NewRecorder()
	traceState = newTraceHarness(traceRec)

	var err error
	tracedApp, err = bootstrap.NewApp(runCtx, bootstrap.Config{
		Pool:   testPool,
		Logger: watermill.NopLogger{},
		CommandMiddlewares: []command.Middleware{
			trace.CommandMiddleware(traceRec, "lending", trace.WithActorExtractor(traceState.actorFromContext)),
		},
		RouterMiddlewares:      []message.HandlerMiddleware{traceState.policyMiddleware()},
		WrapEventSink:          traceState.wrapEventSink,
		WrapProjection:         traceState.wrapProjection,
		WrapForwarderPublisher: traceState.wrapForwarderPublisher,
	})
	if err != nil {
		return fmt.Errorf("create traced app: %w", err)
	}
	if err := tracedApp.Start(runCtx); err != nil {
		return fmt.Errorf("start traced app: %w", err)
	}
	tracedServer = httptest.NewServer(withFlowMiddleware(tracedApp.Handler()))

	untracedApp, err = bootstrap.NewApp(runCtx, bootstrap.Config{
		Pool:   testPool,
		Logger: watermill.NopLogger{},
		RouterMiddlewares: []message.HandlerMiddleware{
			probeMiddleware(&untracedHandlerCalls, &untracedHandlerDone, &untracedHandlerFailed),
		},
	})
	if err != nil {
		return fmt.Errorf("create untraced app: %w", err)
	}
	if err := untracedApp.StartRouter(runCtx); err != nil {
		return fmt.Errorf("start untraced app router: %w", err)
	}
	untracedServer = httptest.NewServer(untracedApp.Handler())
	return nil
}

func closeApps() {
	if tracedServer != nil {
		tracedServer.Close()
		tracedServer = nil
	}
	if untracedServer != nil {
		untracedServer.Close()
		untracedServer = nil
	}
	if tracedApp != nil {
		_ = tracedApp.Close()
		tracedApp = nil
	}
	if untracedApp != nil {
		_ = untracedApp.Close()
		untracedApp = nil
	}
}

func probeMiddleware(calls, done, failed *atomic.Int64) message.HandlerMiddleware {
	return func(next message.HandlerFunc) message.HandlerFunc {
		return func(msg *message.Message) ([]*message.Message, error) {
			calls.Add(1)
			produced, err := next(msg)
			done.Add(1)
			if err != nil {
				failed.Add(1)
			}
			return produced, err
		}
	}
}

func resetHandlerProbes() {
	untracedHandlerCalls.Store(0)
	untracedHandlerDone.Store(0)
	untracedHandlerFailed.Store(0)
}

func resetDB(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, testPool, func(tx pgx.Tx) error {
		if _, execErr := tx.Exec(
			ctx,
			`TRUNCATE TABLE "watermill_offsets_watermill_outbox", "watermill_watermill_outbox", lending.loan_copies, lending.catalog_copies`,
		); execErr != nil {
			return execErr
		}
		_, insertErr := tx.Exec(
			ctx,
			`INSERT INTO "watermill_offsets_watermill_outbox" (consumer_group, offset_acked, last_processed_transaction_id) VALUES ($1, 0, '0')`,
			lendingmessaging.OutboxConsumerGroup,
		)
		return insertErr
	})
	if err != nil {
		t.Fatalf("reset database: %v", err)
	}
	traceState.reset()
}

func waitForHandlerDone(t *testing.T, want int64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for untracedHandlerDone.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d handler completions, got %d", want, untracedHandlerDone.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func doRequest(
	t *testing.T,
	baseURL, method, path, role, actorID, flowKey string,
	body []byte,
) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, baseURL+path, reader)
	if err != nil {
		t.Fatalf("build request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		req.Header.Set(headerActorRole, role)
	}
	if actorID != "" {
		req.Header.Set(headerActorID, actorID)
	}
	if flowKey != "" {
		req.Header.Set(headerTestFlowKey, flowKey)
	}
	resp, err := testHTTPClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return resp.StatusCode, respBody
}

func postJSON(
	t *testing.T,
	baseURL, path, role, actorID, flowKey string,
	payload any,
) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request %s: %v", path, err)
	}
	return doRequest(t, baseURL, http.MethodPost, path, role, actorID, flowKey, body)
}

func fetchCopy(t *testing.T, baseURL, copyID string) (int, queriesv1.CopyView, []byte) {
	t.Helper()
	status, body := doRequest(t, baseURL, http.MethodGet, "/v1/copies/"+copyID, "librarian", "librarian-observer", "", nil)
	var view queriesv1.CopyView
	if status == http.StatusOK {
		if err := json.Unmarshal(body, &view); err != nil {
			t.Fatalf("decode copy view %q: %v", copyID, err)
		}
	}
	return status, view, body
}

func waitForCopyStatus(t *testing.T, baseURL, copyID, wantStatus string) queriesv1.CopyView {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		status, view, body := fetchCopy(t, baseURL, copyID)
		if status == http.StatusOK && view.Status == wantStatus {
			return view
		}
		if time.Now().After(deadline) {
			t.Fatalf(
				"copy %q did not reach status %q: last http=%d body=%s",
				copyID, wantStatus, status, string(body),
			)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
