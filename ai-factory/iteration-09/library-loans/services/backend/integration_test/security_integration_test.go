//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAuthenticatedRESTSecurity(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	setupPatron(t, app, patronID, "Secure Patron", "secure@example.com", "+1 555 010 9000", time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC))

	ctx := context.Background()

	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/"+patronID, "", nil); status != 401 {
		t.Fatalf("missing bearer token: expected 401, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/"+patronID, "not-a-token", nil); status != 401 {
		t.Fatalf("invalid bearer token: expected 401, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/"+patronID, tokenReadOnly, nil); status != 200 {
		t.Fatalf("read token read: expected 200, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/"+patronID, tokenWriteOnly, nil); status != 403 {
		t.Fatalf("write token read: expected 403, got %d body=%v", status, body)
	}

	blockedID := uuid.NewString()
	if status, body := app.requestJSON(ctx, "POST", "/v1/patrons", tokenReadOnly, map[string]any{
		"patron_id": blockedID,
		"full_name": "Should Not Exist",
		"email":     "blocked@example.com",
		"phone":     "+1 555 010 9001",
	}); status != 403 {
		t.Fatalf("read token write: expected 403, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/"+blockedID, tokenLibrarian, nil); status != 404 {
		t.Fatalf("under-scoped write must not persist: expected 404, got %d body=%v", status, body)
	}

	if status, body := app.requestJSON(ctx, "PUT", "/v1/patrons/"+patronID+"/contact", tokenReadOnly, map[string]any{
		"email": "changed@example.com",
		"phone": "+1 555 010 9002",
	}); status != 403 {
		t.Fatalf("read token update: expected 403, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "DELETE", erasePatronContactPath(patronID, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)), tokenReadOnly, nil); status != 403 {
		t.Fatalf("read token erase: expected 403, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/"+patronID, tokenReadOnly, nil); status != 200 || body["email"] != "secure@example.com" || body["contact_erased"] != false {
		t.Fatalf("under-scoped mutations must have no effect: status=%d body=%v", status, body)
	}

	if status, body := app.requestJSON(ctx, "GET", "/v1/patrons/not-a-uuid", tokenReadOnly, nil); status != 400 {
		t.Fatalf("invalid UUID: expected 400, got %d body=%v", status, body)
	}
	if status, body := app.requestJSON(ctx, "POST", "/v1/patrons", tokenLibrarian, map[string]any{"full_name": "missing fields"}); status != 400 {
		t.Fatalf("malformed request body: expected 400, got %d body=%v", status, body)
	}
}
