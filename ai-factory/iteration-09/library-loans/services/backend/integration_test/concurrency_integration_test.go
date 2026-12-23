//go:build integration

package integration_test

import (
	"context"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestConcurrentCheckoutOnlyOneSucceeds(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Concurrent Checkout", "concurrent.checkout@example.com", "+1 555 011 0000", base.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Concurrent Copy", nil, base.Add(-24*time.Hour))

	loanIDs := []string{uuid.NewString(), uuid.NewString()}
	type result struct {
		status int
		body   []byte
		err    error
	}
	results := make(chan result, len(loanIDs))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, loanID := range loanIDs {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			<-start
			status, payload, err := app.requestNoFatal(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
				"loan_id":        id,
				"copy_id":        copyID,
				"patron_id":      patronID,
				"checked_out_at": base.Format(time.RFC3339Nano),
				"due_at":         base.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
			})
			results <- result{status: status, body: payload, err: err}
		}(loanID)
	}
	close(start)
	wg.Wait()
	close(results)

	created, conflicted := 0, 0
	for res := range results {
		if res.err != nil {
			t.Fatalf("concurrent checkout request error: %v", res.err)
		}
		switch res.status {
		case 201:
			created++
		case 409:
			conflicted++
		default:
			t.Fatalf("unexpected concurrent checkout status %d body=%s", res.status, res.body)
		}
	}
	if created != 1 || conflicted != 1 {
		t.Fatalf("expected one 201 and one 409, got created=%d conflicted=%d", created, conflicted)
	}
	waitCopyStatus(t, app, copyID, "on_loan")
}

func TestConcurrentReturnOnlyOneSucceeds(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	checkedOutAt := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Concurrent Return", "concurrent.return@example.com", "+1 555 011 0100", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Concurrent Return Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

	type result struct {
		status int
		body   []byte
		err    error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			status, payload, err := app.requestNoFatal(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
				"condition":   "intact",
				"returned_at": dueAt.Format(time.RFC3339Nano),
			})
			results <- result{status: status, body: payload, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded, conflicted := 0, 0
	for res := range results {
		if res.err != nil {
			t.Fatalf("concurrent return request error: %v", res.err)
		}
		switch res.status {
		case 200:
			succeeded++
		case 409:
			conflicted++
		default:
			t.Fatalf("unexpected concurrent return status %d body=%s", res.status, res.body)
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("expected one 200 and one 409, got succeeded=%d conflicted=%d", succeeded, conflicted)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitAuditCount(t, app, loanID, 1)
}

func TestConcurrentPatronContactUpdates(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Concurrent Contact", "concurrent.contact@example.com", "+1 555 011 0200", base.Add(-48*time.Hour))

	updates := []map[string]any{
		{
			"email":      "concurrent.one@example.com",
			"phone":      "+1 555 011 0201",
			"updated_at": base.Format(time.RFC3339Nano),
		},
		{
			"email":      "concurrent.two@example.com",
			"phone":      "+1 555 011 0202",
			"updated_at": base.Add(time.Minute).Format(time.RFC3339Nano),
		},
	}
	type result struct {
		status int
		body   []byte
		err    error
	}
	results := make(chan result, len(updates))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, payload := range updates {
		wg.Add(1)
		go func(body map[string]any) {
			defer wg.Done()
			<-start
			status, payload, err := app.requestNoFatal(context.Background(), "PUT", "/v1/patrons/"+patronID+"/contact", tokenLibrarian, body)
			results <- result{status: status, body: payload, err: err}
		}(payload)
	}
	close(start)
	wg.Wait()
	close(results)

	for res := range results {
		if res.err != nil {
			t.Fatalf("concurrent contact update error: %v", res.err)
		}
		if res.status != 200 {
			t.Fatalf("expected retried contact update to succeed, got %d body=%s", res.status, res.body)
		}
	}
	status, body := app.requestJSON(context.Background(), "GET", "/v1/patrons/"+patronID, tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("get patron after concurrent updates: status=%d body=%v", status, body)
	}
	email := mustString(t, body["email"])
	if email != "concurrent.one@example.com" && email != "concurrent.two@example.com" {
		t.Fatalf("unexpected final email: %v", email)
	}
	status, lookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape(email), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("lookup final email status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 1 {
		t.Fatalf("expected final email to be lookupable once, got %v", lookup)
	}
}
