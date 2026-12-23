//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/treasury-ledger/internal/bootstrap"
	"example.com/treasury-ledger/internal/delivery/httpapi"
)

const (
	customerAID             = "11111111-1111-4111-8111-111111111111"
	customerBID             = "22222222-2222-4222-8222-222222222222"
	customerAToken          = "customer-a-token"
	customerBToken          = "customer-b-token"
	ledgerToken             = "ledger-reader-token"
	ledgerReaderID          = "ledger-reader-1"
	complianceReaderToken   = "compliance-reader-token"
	complianceReaderID      = "compliance-reader-1"
	complianceReviewerToken = "compliance-reviewer-token"
	complianceReviewerID    = "compliance-reviewer-1"
	webhookSecret           = "test-webhook-secret"
	flowHeader              = "X-Test-Flow-Key"
)

type testEnv struct {
	t               *testing.T
	ctx             context.Context
	cancel          context.CancelFunc
	app             *bootstrap.App
	cfg             bootstrap.Config
	hooks           bootstrap.Hooks
	httpMiddlewares []func(http.Handler) http.Handler
	server          *httptest.Server
	provider        *mockProvider
	notifier        *mockNotifier
	pool            *pgxpool.Pool
	flowKey         string
}

func startTestEnv(t *testing.T, configure func(*bootstrap.Hooks, *bootstrap.Config)) *testEnv {
	t.Helper()
	return startTestEnvWithHTTP(t, configure)
}

func startTestEnvWithHTTP(t *testing.T, configure func(*bootstrap.Hooks, *bootstrap.Config), httpMiddlewares ...func(http.Handler) http.Handler) *testEnv {
	t.Helper()
	resetDatabase(t)

	provider := newMockProvider(t)
	notifier := newMockNotifier(t)
	cfg := newTestConfig(provider, notifier)
	hooks := bootstrap.Hooks{}
	if configure != nil {
		configure(&hooks, &cfg)
	}

	ctx, cancel := context.WithCancel(context.Background())
	app, err := bootstrap.New(ctx, cfg, hooks)
	if err != nil {
		cancel()
		t.Fatalf("build app: %v", err)
	}
	httpServer, err := httpapi.NewServer(app.Commands(), app.Queries(), newHTTPConfig(), httpMiddlewares...)
	if err != nil {
		app.Close()
		cancel()
		t.Fatalf("build HTTP server: %v", err)
	}
	server := httptest.NewServer(httpServer.Handler())
	if err := app.StartWorker(ctx); err != nil {
		server.Close()
		app.Close()
		cancel()
		t.Fatalf("start worker: %v", err)
	}
	pool, err := bootstrap.NewPool(context.Background(), testDatabaseURL)
	if err != nil {
		server.Close()
		app.Close()
		cancel()
		t.Fatalf("connect test pool: %v", err)
	}
	env := &testEnv{
		t:               t,
		ctx:             ctx,
		cancel:          cancel,
		app:             app,
		cfg:             cfg,
		hooks:           hooks,
		httpMiddlewares: httpMiddlewares,
		server:          server,
		provider:        provider,
		notifier:        notifier,
		pool:            pool,
	}
	t.Cleanup(func() {
		server.Close()
		app.StopWorker()
		app.Close()
		pool.Close()
		cancel()
	})
	return env
}

func newHTTPTestServer(t *testing.T, app *bootstrap.App, middlewares ...func(http.Handler) http.Handler) *httptest.Server {
	t.Helper()
	httpServer, err := httpapi.NewServer(app.Commands(), app.Queries(), newHTTPConfig(), middlewares...)
	if err != nil {
		t.Fatalf("build HTTP server: %v", err)
	}
	server := httptest.NewServer(httpServer.Handler())
	t.Cleanup(server.Close)
	return server
}

func newTestConfig(provider *mockProvider, notifier *mockNotifier) bootstrap.Config {
	return bootstrap.Config{
		DatabaseURL:                testDatabaseURL,
		PaymentProviderURL:         provider.server.URL,
		PaymentProviderAPIKey:      "provider-api-key",
		CustomerNotifierURL:        notifier.server.URL,
		CustomerNotifierAPIKey:     "notifier-api-key",
		ComplianceReviewThresholds: map[string]int64{"USD": 1_000_000, "EUR": 1_000_000},
		KEKBase64:                  testKEK,
		KEKID:                      "local-v1",
	}
}

func newHTTPConfig() httpapi.Config {
	return httpapi.Config{
		HTTPAddr: ":0",
		APIUsers: []httpapi.TokenUser{
			{Token: customerAToken, PrincipalID: customerAID, Role: httpapi.RoleCustomer},
			{Token: customerBToken, PrincipalID: customerBID, Role: httpapi.RoleCustomer},
			{Token: ledgerToken, PrincipalID: ledgerReaderID, Role: httpapi.RoleLedgerReader},
			{Token: complianceReaderToken, PrincipalID: complianceReaderID, Role: httpapi.RoleComplianceReader},
			{Token: complianceReviewerToken, PrincipalID: complianceReviewerID, Role: httpapi.RoleComplianceReviewer},
		},
		PaymentProviderWebhookSecret: webhookSecret,
		WebhookTolerance:             300 * time.Second,
	}
}
