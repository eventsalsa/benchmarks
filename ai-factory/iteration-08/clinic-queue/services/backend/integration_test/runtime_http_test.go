//go:build integration

package integration_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	deliveryhttp "clinic-queue/backend/internal/delivery/http"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

type actorContextKey struct{}

func actorFromContext(ctx context.Context) string {
	actor, _ := ctx.Value(actorContextKey{}).(string)
	return actor
}

func actorFromAuthorization(header string) string {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	switch strings.TrimSpace(strings.TrimPrefix(header, prefix)) {
	case tokenReceptionist:
		return "Receptionist"
	case tokenClinician:
		return "Clinician"
	case tokenAdmin:
		return "Admin"
	default:
		return ""
	}
}

func withActorContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if actor := actorFromAuthorization(r.Header.Get("Authorization")); actor != "" {
			r = r.WithContext(context.WithValue(r.Context(), actorContextKey{}, actor))
		}
		next.ServeHTTP(w, r)
	})
}

func newTestHTTPHandler(commandBus *command.Bus, queryBus *query.Bus) (http.Handler, error) {
	authenticator := deliveryhttp.NewStaticTokenAuthenticator(map[string]deliveryhttp.Principal{
		tokenReceptionist: {Subject: "receptionist-1", Roles: []string{"receptionist"}},
		tokenClinician:    {Subject: "clinician-1", Roles: []string{"clinician"}},
		tokenAdmin:        {Subject: "admin-1", Roles: []string{"admin"}},
	})
	security := &deliveryhttp.SecurityHandler{Authenticator: authenticator}
	handler := deliveryhttp.NewHandler(commandBus, queryBus, time.Now)
	return ogenapi.NewServer(
		handler,
		security,
		ogenapi.WithErrorHandler(deliveryhttp.ErrorHandler),
	)
}

func (r *testRuntime) request(
	ctx context.Context,
	method, path, token, body string,
) *httptest.ResponseRecorder {
	if ctx == nil {
		ctx = context.Background()
	}
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader).WithContext(ctx)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.handler.ServeHTTP(rec, req)
	return rec
}

func (r *testRuntime) mustRequest(
	ctx context.Context,
	method, path, token, body string,
	wantStatus int,
) *httptest.ResponseRecorder {
	r.t.Helper()
	rec := r.request(ctx, method, path, token, body)
	if rec.Code != wantStatus {
		r.t.Fatalf("%s %s status = %d, want %d; body=%s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	return rec
}

func (r *testRuntime) scenarioRequest(
	flowKey, method, path, token, body string,
	wantStatus int,
) *httptest.ResponseRecorder {
	r.t.Helper()
	ctx := context.Background()
	if flowKey != "" {
		ctx = choreo.WithFlowKey(ctx, flowKey)
	}
	return r.mustRequest(ctx, method, path, token, body, wantStatus)
}
