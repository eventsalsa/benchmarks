//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCopyRegistrationFlow(t *testing.T) {
	app := newTestApp(t)
	copyID := uuid.NewString()
	addedAt := time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)
	isbn := "978-0-13-110362-7"

	ctx := flowContext("copy-registration")
	status, body := app.requestJSON(ctx, "POST", "/v1/copies", tokenLibrarian, map[string]any{
		"copy_id":  copyID,
		"title":    "The C Programming Language",
		"isbn":     isbn,
		"added_at": addedAt.Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("add copy status=%d body=%v", status, body)
	}
	if body["copy_id"] != copyID || body["title"] != "The C Programming Language" || body["isbn"] != isbn || body["status"] != "available" {
		t.Fatalf("unexpected copy response: %v", body)
	}

	status, fetched := app.requestJSON(context.Background(), "GET", "/v1/copies/"+copyID, tokenLibrarian, nil)
	if status != 200 || fetched["status"] != "available" || fetched["title"] != "The C Programming Language" {
		t.Fatalf("get copy status=%d body=%v", status, fetched)
	}
}
