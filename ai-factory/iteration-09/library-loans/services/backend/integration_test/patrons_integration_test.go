//go:build integration

package integration_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPatronRegistrationFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	registeredAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

	ctx := flowContext("patron-registration")
	status, body := app.requestJSON(ctx, "POST", "/v1/patrons", tokenLibrarian, map[string]any{
		"patron_id":     patronID,
		"full_name":     "Ada Lovelace",
		"email":         "Ada@Example.com",
		"phone":         "+1 (555) 010-1000",
		"registered_at": registeredAt.Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("register patron status=%d body=%v", status, body)
	}
	if body["patron_id"] != patronID || body["full_name"] != "Ada Lovelace" || body["email"] != "Ada@Example.com" || body["phone"] != "+1 (555) 010-1000" {
		t.Fatalf("unexpected patron response: %v", body)
	}
	if body["contact_erased"] != false {
		t.Fatalf("expected contact_erased false, got %v", body["contact_erased"])
	}

	status, lookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape("  ada@example.com  "), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("find patron status=%d body=%v", status, lookup)
	}
	items, _ := lookup["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one email match, got %v", lookup)
	}
}

func TestPatronContactUpdateFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	registeredAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Grace Hopper", "grace@example.com", "+1 555 010 2000", registeredAt)

	ctx := flowContext("patron-contact-update")
	updatedAt := registeredAt.Add(24 * time.Hour)
	status, body := app.requestJSON(ctx, "PUT", "/v1/patrons/"+patronID+"/contact", tokenLibrarian, map[string]any{
		"email":      "grace.hopper@example.com",
		"phone":      "+1 555 010 2999",
		"updated_at": updatedAt.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("update contact status=%d body=%v", status, body)
	}
	if body["email"] != "grace.hopper@example.com" || body["phone"] != "+1 555 010 2999" {
		t.Fatalf("unexpected updated patron: %v", body)
	}
	status, oldLookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape("grace@example.com"), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("old email lookup status=%d body=%v", status, oldLookup)
	}
	if items, _ := oldLookup["items"].([]any); len(items) != 0 {
		t.Fatalf("expected old email not to match, got %v", oldLookup)
	}
	status, newLookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape("grace.hopper@example.com"), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("new email lookup status=%d body=%v", status, newLookup)
	}
	if items, _ := newLookup["items"].([]any); len(items) != 1 {
		t.Fatalf("expected new email to match, got %v", newLookup)
	}
}

func TestPatronContactErasureFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	setupPatron(t, app, patronID, "Alan Turing", "alan@example.com", "+44 20 7946 0000", time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))

	ctx := flowContext("patron-contact-erasure")
	erasedAt := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	status, body := app.requestJSON(ctx, "DELETE", erasePatronContactPath(patronID, erasedAt), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("erase contact status=%d body=%v", status, body)
	}
	status, patron := app.requestJSON(context.Background(), "GET", "/v1/patrons/"+patronID, tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("get erased patron status=%d body=%v", status, patron)
	}
	if patron["contact_erased"] != true || patron["email"] != "" || patron["phone"] != "" || patron["full_name"] != "Alan Turing" {
		t.Fatalf("unexpected erased patron: %v", patron)
	}
	status, lookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape("alan@example.com"), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("email lookup after erasure status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 0 {
		t.Fatalf("expected erased email lookup to return no matches, got %v", lookup)
	}
	// Repeating erasure is an idempotent no-op.
	status, body = app.requestJSON(context.Background(), "DELETE", erasePatronContactPath(patronID, erasedAt.Add(time.Hour)), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("repeat erase status=%d body=%v", status, body)
	}
}

func TestPatronContactUpdateAfterErasureRejectedFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	setupPatron(t, app, patronID, "Katherine Johnson", "katherine@example.com", "+1 555 010 3000", time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC))
	erasedAt := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	status, body := app.requestJSON(context.Background(), "DELETE", erasePatronContactPath(patronID, erasedAt), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("setup erase status=%d body=%v", status, body)
	}

	ctx := flowContext("patron-contact-update-after-erasure-rejected")
	status, body = app.requestJSON(ctx, "PUT", "/v1/patrons/"+patronID+"/contact", tokenLibrarian, map[string]any{
		"email": "katherine@example.com",
		"phone": "+1 555 010 3001",
	})
	if status != 409 {
		t.Fatalf("expected 409 for update after erasure, got %d body=%v", status, body)
	}
}
