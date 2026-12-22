package http_test

import (
	"context"
	"net/http"
	"testing"

	deliveryhttp "clinic-queue/backend/internal/delivery/http"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

func TestBearerAuthRejectsMissingAndInvalidTokens(t *testing.T) {
	stub := newStubBuses()
	srv := newTestServer(t, stub)

	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
	}{
		{name: "missing header", method: http.MethodGet, path: "/patients/pat-1"},
		{name: "invalid token", method: http.MethodGet, path: "/patients/pat-1", token: "bogus-token"},
		{name: "empty bearer", method: http.MethodPost, path: "/patients", token: " ", body: `{"patient_id":"pat-1","full_name":"Ada","contact_info":"ada@example.com"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			assertErrorResponse(t, resp, body, http.StatusUnauthorized, "unauthorized")
		})
	}
	if stub.commandCount() != 0 {
		t.Fatalf("unauthenticated request dispatched %d commands", stub.commandCount())
	}
}

func TestBearerAuthEnforcesRolesBeforeCommandDispatch(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
	}{
		{
			name:   "receptionist cannot erase patient",
			method: http.MethodDelete,
			path:   "/patients/pat-1",
			token:  receptionistToken,
		},
		{
			name:   "receptionist cannot erase consultation records",
			method: http.MethodDelete,
			path:   "/consultations/patients/pat-1",
			token:  receptionistToken,
		},
		{
			name:   "receptionist cannot issue kiosk token",
			method: http.MethodPost,
			path:   "/kiosk-tokens/kiosk-1",
			token:  receptionistToken,
			body:   `{"token":"secret"}`,
		},
		{
			name:   "clinician cannot register patient",
			method: http.MethodPost,
			path:   "/patients",
			token:  clinicianToken,
			body:   `{"patient_id":"pat-1","full_name":"Ada","contact_info":"ada@example.com"}`,
		},
		{
			name:   "clinician cannot check in patient",
			method: http.MethodPost,
			path:   "/queue-entries/qe-1/check-in",
			token:  clinicianToken,
			body:   `{"patient_id":"pat-1","display_name":"Ada"}`,
		},
		{
			name:   "receptionist cannot start consultation",
			method: http.MethodPost,
			path:   "/consultations",
			token:  receptionistToken,
			body:   `{"consultation_id":"cons-1","patient_id":"pat-1","room":"Room 1","patient_display_name":"Ada"}`,
		},
		{
			name:   "receptionist cannot record clinical note",
			method: http.MethodPost,
			path:   "/consultations/cons-1/notes",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1","note_text":"note"}`,
		},
		{
			name:   "receptionist cannot read consultation summary",
			method: http.MethodGet,
			path:   "/consultations/cons-1",
			token:  receptionistToken,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubBuses()
			srv := newTestServer(t, stub)
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			assertErrorResponse(t, resp, body, http.StatusForbidden, "forbidden")
			if stub.commandCount() != 0 {
				t.Fatalf("forbidden request dispatched %d commands", stub.commandCount())
			}
		})
	}
}

func TestBearerAuthFailsClosedForUnmappedOperation(t *testing.T) {
	authenticator := deliveryhttp.NewStaticTokenAuthenticator(map[string]deliveryhttp.Principal{
		"token": {Subject: "user-1", Roles: []string{"admin"}},
	})
	security := &deliveryhttp.SecurityHandler{Authenticator: authenticator}
	if _, err := security.HandleBearerAuth(
		context.Background(),
		"UnmappedOperation",
		ogenapi.BearerAuth{Token: "token"},
	); err == nil {
		t.Fatal("expected unmapped operation to be denied")
	}
}

func TestStaticTokenAuthenticatorRejectsUnknownTokens(t *testing.T) {
	authenticator := deliveryhttp.NewStaticTokenAuthenticator(map[string]deliveryhttp.Principal{
		"known-token": {Subject: "user-1", Roles: []string{"receptionist"}},
	})
	if _, ok := authenticator.Authenticate("known-token"); !ok {
		t.Fatal("expected configured token to authenticate")
	}
	for _, token := range []string{"", "unknown-token", "known-token "} {
		if _, ok := authenticator.Authenticate(token); ok {
			t.Fatalf("token %q unexpectedly authenticated", token)
		}
	}
}

func TestBearerAuthAllowsMatchingRoles(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
	}{
		{
			name:   "receptionist registers patient",
			method: http.MethodPost,
			path:   "/patients",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1","full_name":"Ada","contact_info":"ada@example.com"}`,
		},
		{
			name:   "clinician starts consultation",
			method: http.MethodPost,
			path:   "/consultations",
			token:  clinicianToken,
			body:   `{"consultation_id":"cons-1","patient_id":"pat-1","room":"Room 1","patient_display_name":"Ada"}`,
		},
		{
			name:   "clinician records note",
			method: http.MethodPost,
			path:   "/consultations/cons-1/notes",
			token:  clinicianToken,
			body:   `{"patient_id":"pat-1","note_text":"note"}`,
		},
		{
			name:   "admin erases patient",
			method: http.MethodDelete,
			path:   "/patients/pat-1",
			token:  adminToken,
		},
		{
			name:   "admin erases consultation records",
			method: http.MethodDelete,
			path:   "/consultations/patients/pat-1",
			token:  adminToken,
		},
		{
			name:   "admin issues kiosk token",
			method: http.MethodPost,
			path:   "/kiosk-tokens/kiosk-1",
			token:  adminToken,
			body:   `{"token":"secret"}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubBuses()
			srv := newTestServer(t, stub)
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			if resp.StatusCode != http.StatusNoContent {
				t.Fatalf("status = %d, want 204; body=%s", resp.StatusCode, body)
			}
			if stub.commandCount() != 1 {
				t.Fatalf("dispatched %d commands, want 1", stub.commandCount())
			}
		})
	}
}
