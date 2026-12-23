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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"

	"clinicqueue.dev/backend/internal/bootstrap"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

const (
	receptionistToken = "receptionist-token"
	adminToken        = "admin-token"
	privacyToken      = "privacy-token"
	clinicianToken    = "clinician-token"
)

var databaseURL string

func TestMain(m *testing.M) {
	ctx := context.Background()
	cleanup := func() {}
	if envURL := os.Getenv("TEST_DATABASE_URL"); envURL != "" {
		databaseURL = envURL
	} else {
		pgContainer, err := postgres.Run(ctx,
			"postgres:17-alpine",
			postgres.WithDatabase("clinic_queue_test"),
			postgres.WithUsername("postgres"),
			postgres.WithPassword("postgres"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute)),
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
			os.Exit(1)
		}
		cleanup = func() { _ = pgContainer.Terminate(ctx) }
		connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
			cleanup()
			os.Exit(1)
		}
		databaseURL = connStr
	}
	if err := resetDatabase(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "reset database: %v\n", err)
		cleanup()
		os.Exit(1)
	}
	code := m.Run()
	if out := os.Getenv("CHOREO_TRACE_OUT"); out != "" {
		if err := traceRecorder.WriteSnapshotOrRaw(out); err != nil {
			fmt.Fprintf(os.Stderr, "write choreo trace: %v\n", err)
			code = 1
		}
	}
	cleanup()
	os.Exit(code)
}

func waitForConsultationPatient(env *testEnv, patientID, wantStatus string) {
	env.t.Helper()
	env.waitFor(30*time.Second, "consultation patient status "+wantStatus, func() bool {
		status, payload := env.request(http.MethodGet, "/consultation-patients/"+patientID, clinicianToken, nil, nil)
		if status != http.StatusOK {
			return false
		}
		var view struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(payload, &view); err != nil {
			return false
		}
		return view.Status == wantStatus
	})
}

func waitForConsultationErasure(env *testEnv, patientID string) {
	env.t.Helper()
	waitForConsultationPatient(env, patientID, "erased")
}

func resetDatabase(ctx context.Context) error {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS reception CASCADE`); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS consultation CASCADE`); err != nil {
		return err
	}
	return nil
}

func (e *testEnv) withFlow(flowKey string) *testEnv {
	clone := *e
	clone.flowKey = flowKey
	return &clone
}

func withFlowHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey := r.Header.Get("X-Choreo-Flow-Key"); flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		next.ServeHTTP(w, r)
	})
}

type testEnv struct {
	t       *testing.T
	ctx     context.Context
	app     *bootstrap.App
	server  *httptest.Server
	cfg     bootstrap.Config
	client  *http.Client
	flowKey string
}

func newTestEnv(t *testing.T, hooks bootstrap.Hooks) *testEnv {
	t.Helper()
	return newTestEnvWithConfig(t, testConfig(), hooks)
}

func newTestEnvWithConfig(t *testing.T, cfg bootstrap.Config, hooks bootstrap.Hooks) *testEnv {
	t.Helper()
	cfg.Hooks = hooks
	ctx := context.Background()

	app, err := bootstrap.New(ctx, cfg)
	if err != nil {
		t.Fatalf("bootstrap.New: %v", err)
	}
	if err := app.StartWorkers(ctx); err != nil {
		app.Stop()
		t.Fatalf("StartWorkers: %v", err)
	}
	externalTrace := trace.ExternalWebhookMiddleware(traceRecorder, "reception", "Kiosk",
		trace.WithInboundACL("Kiosk Check-In ACL"),
		trace.WithWebhookMatcher(func(r *http.Request) bool {
			return r.Method == http.MethodPost && r.URL.Path == "/kiosk/check-ins" && r.Header.Get("X-Choreo-Flow-Key") != ""
		}),
		trace.WithWebhookResolver(func(*http.Request) (string, string) {
			return "Kiosk", "Kiosk Check-In ACL"
		}),
	)
	server := httptest.NewServer(withFlowHeader(externalTrace(app.HTTPHandler())))
	env := &testEnv{
		t:      t,
		ctx:    ctx,
		app:    app,
		server: server,
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
	}
	t.Cleanup(func() {
		server.Close()
		app.Stop()
	})
	return env
}

func testConfig() bootstrap.Config {
	key := func(seed byte) []byte {
		out := make([]byte, 32)
		for i := range out {
			out[i] = seed + byte(i)
		}
		return out
	}
	return bootstrap.Config{
		DatabaseURL:           databaseURL,
		ReceptionKEKID:        "reception-kek-v1",
		ReceptionMasterKey:    key(1),
		ConsultationKEKID:     "consultation-kek-v1",
		ConsultationMasterKey: key(2),
		TransitKEKID:          "reception-consultation-transit",
		TransitMasterKey:      key(3),
		PatientEmailBidxKey:   key(4),
		KioskHMACKey:          key(5),
		StaffTokens: map[string]shared.Role{
			receptionistToken: shared.RoleReceptionist,
			adminToken:        shared.RoleReceptionAdmin,
			privacyToken:      shared.RolePrivacyOfficer,
			clinicianToken:    shared.RoleClinician,
		},
		PoolMaxConns: 20,
	}
}

func (e *testEnv) request(method, path, token string, body any, headers map[string]string) (int, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(e.ctx, method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if e.flowKey != "" {
		req.Header.Set("X-Choreo-Flow-Key", e.flowKey)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, payload
}

func (e *testEnv) mustJSON(method, path, token string, body any, headers map[string]string, wantStatus int, out any) {
	e.t.Helper()
	status, payload := e.request(method, path, token, body, headers)
	if status != wantStatus {
		e.t.Fatalf("%s %s: status = %d, want %d, body=%s", method, path, status, wantStatus, string(payload))
	}
	if out != nil {
		if err := json.Unmarshal(payload, out); err != nil {
			e.t.Fatalf("decode %s %s response %q: %v", method, path, string(payload), err)
		}
	}
}

func (e *testEnv) registerPatient(id, name, dob, email, phone string) {
	e.t.Helper()
	body := map[string]any{
		"patientId":   id,
		"fullName":    name,
		"dateOfBirth": dob,
		"email":       email,
		"phone":       phone,
	}
	e.mustJSON(http.MethodPost, "/patients", receptionistToken, body, nil, http.StatusCreated, nil)
}

func (e *testEnv) waitFor(timeout time.Duration, what string, fn func() bool) {
	e.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	e.t.Fatalf("timed out waiting for %s", what)
}

func unique(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func containsPlaintext(payload []byte, needles ...string) bool {
	for _, needle := range needles {
		if needle != "" && strings.Contains(string(payload), needle) {
			return true
		}
	}
	return false
}
