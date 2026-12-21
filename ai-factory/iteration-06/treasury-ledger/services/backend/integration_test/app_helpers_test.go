//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eventsalsa.dev/choreo"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/bootstrap"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

func startTracedApp(t *testing.T, background bool, gatewayURL string) *bootstrap.App {
	t.Helper()
	return startTracedAppWith(t, background, gatewayURL, nil)
}

func startTracedAppWith(
	t *testing.T,
	background bool,
	gatewayURL string,
	configure func(*bootstrap.Hooks),
) *bootstrap.App {
	t.Helper()
	hooks := traceHooks(recorder)
	if configure != nil {
		configure(&hooks)
	}
	return startApp(t, background, gatewayURL, hooks)
}

func startUntracedApp(
	t *testing.T,
	background bool,
	gatewayURL string,
	configure func(*bootstrap.Hooks),
) *bootstrap.App {
	t.Helper()
	hooks := bootstrap.Hooks{}
	if configure != nil {
		configure(&hooks)
	}
	return startApp(t, background, gatewayURL, hooks)
}

func startApp(
	t *testing.T,
	background bool,
	gatewayURL string,
	hooks bootstrap.Hooks,
) *bootstrap.App {
	t.Helper()
	cfg := bootstrap.Config{
		Pool:              testPool,
		SkipMigrations:    true,
		DisableBackground: !background,
		BankPayoutBaseURL: gatewayURL,
		HTTPClient:        &http.Client{Timeout: 2 * time.Second},
		Hooks:             hooks,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	app, err := bootstrap.New(ctx, cfg)
	if err != nil {
		t.Fatalf("bootstrap.New: %v", err)
	}
	t.Cleanup(func() {
		app.Stop()
		if background {
			waitForConsumersStopped(t)
		}
	})
	return app
}

func startHTTPServer(t *testing.T, app *bootstrap.App, flowKey string) *httptest.Server {
	t.Helper()
	router := rest.NewRouter(app.Commands(), app.Queries())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flowKey != "" {
			r = r.WithContext(choreo.WithFlowKey(r.Context(), flowKey))
		}
		router.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}
