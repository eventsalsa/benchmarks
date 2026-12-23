//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/bootstrap"
	publicevents "example.com/library-lending/backend/internal/component/lending/public/events"
	lendinghttp "example.com/library-lending/backend/internal/delivery/http/lending"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
)

const (
	tokenReadOnly  = "test-read-token"
	tokenWriteOnly = "test-write-token"
	tokenLibrarian = "test-librarian-token"
)

var testTokens = map[string][]string{
	tokenReadOnly:  {lendinghttp.ScopeRead},
	tokenWriteOnly: {lendinghttp.ScopeWrite},
	tokenLibrarian: {lendinghttp.ScopeRead, lendinghttp.ScopeWrite},
}

type publishedContract struct {
	Topic    string
	Payload  []byte
	Metadata map[string]string
}

type testApp struct {
	t      *testing.T
	app    *bootstrap.App
	server *httptest.Server
	client *http.Client
	router *message.Router

	publishedMu sync.Mutex
	published   []publishedContract
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	resetDatabase(t)
	ctx := context.Background()
	cfg := bootstrap.Config{
		DatabaseURL:   testDatabaseURL,
		KEK:           testKEK,
		BlindIndexKey: testBlindIndex,
		APITokens:     testTokens,
		HTTPAddr:      ":0",
	}
	app, err := bootstrap.New(ctx, cfg, bootstrap.Options{
		Logger: watermill.NopLogger{},
		CommandMiddlewares: []command.Middleware{
			traceCommandMiddleware(traceRecorder),
		},
		PolicyWrapper:   tracePolicyWrapper(traceRecorder),
		OutboxDecorator: traceOutboxDecorator(traceRecorder),
		PoolMaxConns:    8,
	})
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	if got := app.Pool().Config().MaxConns; got != 8 {
		app.Close()
		t.Fatalf("integration test pool MaxConns=%d, want 8", got)
	}
	if err := app.StartWorkers(ctx); err != nil {
		app.Close()
		t.Fatalf("start workers: %v", err)
	}

	a := &testApp{t: t, app: app}
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 2 * time.Second}, watermill.NopLogger{})
	if err != nil {
		app.Shutdown(context.Background())
		app.Close()
		t.Fatalf("create contract router: %v", err)
	}
	router.AddConsumerHandler("trace_loan_returned_contract", publicevents.TopicLoanReturned, app.Broker(), a.contractHandler(publicevents.TopicLoanReturned))
	router.AddConsumerHandler("trace_late_fee_contract", publicevents.TopicLateFeeAssessed, app.Broker(), a.contractHandler(publicevents.TopicLateFeeAssessed))
	a.router = router
	routerCtx, cancelRouter := context.WithCancel(context.Background())
	go func() {
		_ = router.Run(routerCtx)
	}()
	select {
	case <-router.Running():
	case <-time.After(5 * time.Second):
		cancelRouter()
		_ = app.Shutdown(context.Background())
		app.Close()
		t.Fatal("contract trace router did not start")
	}

	api, err := lendinghttp.NewServer(app.CommandBus(), app.QueryBus(), testTokens)
	if err != nil {
		cancelRouter()
		_ = router.Close()
		_ = app.Shutdown(context.Background())
		app.Close()
		t.Fatalf("create HTTP server: %v", err)
	}
	a.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := r.Header.Get("X-Choreo-Flow-Key"); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		api.ServeHTTP(w, r)
	}))
	a.client = &http.Client{Timeout: 10 * time.Second}

	t.Cleanup(func() {
		a.server.Close()
		cancelRouter()
		_ = router.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = app.Shutdown(shutdownCtx)
		app.Close()
	})
	return a
}

func resetDatabase(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	defer conn.Close(ctx)
	statements := []string{
		`TRUNCATE TABLE outbox_offsets`,
		`TRUNCATE TABLE outbox_messages`,
		`TRUNCATE TABLE return_audit_entries, late_fees, active_copy_loans, loans, copies, patrons, infrastructure.encryption_keys_tombstones, infrastructure.encryption_keys CASCADE`,
		`INSERT INTO outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id) VALUES ('lending.outbox_forwarder', 0, '0') ON CONFLICT (consumer_group) DO UPDATE SET offset_acked = 0, last_processed_transaction_id = '0'`,
	}
	for _, stmt := range statements {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			t.Fatalf("reset database statement %q: %v", stmt, err)
		}
	}
}

func (a *testApp) request(ctx context.Context, method, path, token string, body any) (int, []byte) {
	a.t.Helper()
	status, payload, err := a.requestNoFatal(ctx, method, path, token, body)
	if err != nil {
		a.t.Fatalf("%s %s failed: %v", method, path, err)
	}
	return status, payload
}

func (a *testApp) requestNoFatal(ctx context.Context, method, path, token string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.server.URL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if flowKey := choreo.FlowKeyFromContext(ctx); flowKey != "" {
		req.Header.Set("X-Choreo-Flow-Key", flowKey)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, payload, nil
}

func (a *testApp) requestJSON(ctx context.Context, method, path, token string, body any) (int, map[string]any) {
	a.t.Helper()
	status, payload := a.request(ctx, method, path, token, body)
	if len(payload) == 0 {
		return status, nil
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		a.t.Fatalf("decode response %s: %v (body=%s)", path, err, payload)
	}
	return status, decoded
}

func (a *testApp) contractHandler(topic string) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		metaCopy := make(map[string]string, len(msg.Metadata))
		for key, value := range msg.Metadata {
			metaCopy[key] = value
		}
		payloadCopy := append([]byte(nil), msg.Payload...)
		recordContractTrace(traceRecorder, topic, metaCopy)
		a.publishedMu.Lock()
		a.published = append(a.published, publishedContract{Topic: topic, Payload: payloadCopy, Metadata: metaCopy})
		a.publishedMu.Unlock()
		return nil
	}
}

func (a *testApp) awaitContract(t *testing.T, topic string, minCount int) []publishedContract {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		a.publishedMu.Lock()
		var matches []publishedContract
		for _, msg := range a.published {
			if msg.Topic == topic {
				matches = append(matches, msg)
			}
		}
		a.publishedMu.Unlock()
		if len(matches) >= minCount {
			return matches
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d messages on %s (got %d)", minCount, topic, len(matches))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (a *testApp) publishedSnapshot() []publishedContract {
	a.publishedMu.Lock()
	defer a.publishedMu.Unlock()
	return append([]publishedContract(nil), a.published...)
}
