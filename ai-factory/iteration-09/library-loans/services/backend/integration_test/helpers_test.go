//go:build integration

package integration_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"github.com/jackc/pgx/v5"
)

func flowContext(slug string) context.Context {
	return choreo.WithFlowKey(context.Background(), slug)
}

func setupPatron(t *testing.T, app *testApp, id, fullName, email, phone string, registeredAt time.Time) {
	t.Helper()
	status, body := app.requestJSON(context.Background(), "POST", "/v1/patrons", tokenLibrarian, map[string]any{
		"patron_id":     id,
		"full_name":     fullName,
		"email":         email,
		"phone":         phone,
		"registered_at": registeredAt.Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("setup patron %s: status %d body %v", id, status, body)
	}
}

func setupCopy(t *testing.T, app *testApp, id, title string, isbn *string, addedAt time.Time) {
	t.Helper()
	payload := map[string]any{
		"copy_id":  id,
		"title":    title,
		"added_at": addedAt.Format(time.RFC3339Nano),
	}
	if isbn != nil {
		payload["isbn"] = *isbn
	}
	status, body := app.requestJSON(context.Background(), "POST", "/v1/copies", tokenLibrarian, payload)
	if status != 201 {
		t.Fatalf("setup copy %s: status %d body %v", id, status, body)
	}
}

func setupActiveLoan(t *testing.T, app *testApp, loanID, copyID, patronID string, checkedOutAt, dueAt time.Time) {
	t.Helper()
	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        copyID,
		"patron_id":      patronID,
		"checked_out_at": checkedOutAt.Format(time.RFC3339Nano),
		"due_at":         dueAt.Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("setup loan %s: status %d body %v", loanID, status, body)
	}
	waitCopyStatus(t, app, copyID, "on_loan")
}

func waitCopyStatus(t *testing.T, app *testApp, copyID, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last map[string]any
	var lastStatus int
	for {
		status, body := app.requestJSON(context.Background(), "GET", "/v1/copies/"+copyID, tokenLibrarian, nil)
		lastStatus, last = status, body
		if status == 200 && body["status"] == want {
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("copy %s did not reach status %q (last status=%d body=%v)", copyID, want, lastStatus, last)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitAuditCount(t *testing.T, app *testApp, loanID string, want int) []any {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		status, body := app.requestJSON(context.Background(), "GET", "/v1/audit/returns?loan_id="+url.QueryEscape(loanID), tokenLibrarian, nil)
		if status == 200 {
			items, _ := body["items"].([]any)
			if len(items) >= want {
				return items
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("audit entries for loan %s did not reach %d (last status=%d body=%v)", loanID, want, status, body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitLateFee(t *testing.T, app *testApp, loanID string, wantPresent bool) map[string]any {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var lastStatus int
	var lastBody map[string]any
	for {
		status, body := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID+"/late-fee", tokenLibrarian, nil)
		lastStatus, lastBody = status, body
		if wantPresent && status == 200 {
			return body
		}
		if !wantPresent && status == 404 {
			// Wait briefly to allow any erroneous asynchronous assessment to surface.
			time.Sleep(200 * time.Millisecond)
			statusAfter, bodyAfter := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID+"/late-fee", tokenLibrarian, nil)
			if statusAfter == 404 {
				return bodyAfter
			}
			lastStatus, lastBody = statusAfter, bodyAfter
		}
		if time.Now().After(deadline) {
			t.Fatalf("late fee for loan %s presence=%v not satisfied (last status=%d body=%v)", loanID, wantPresent, lastStatus, lastBody)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func mustInt(t *testing.T, value any) int64 {
	t.Helper()
	number, ok := value.(float64)
	if !ok {
		t.Fatalf("expected numeric value, got %T (%v)", value, value)
	}
	return int64(number)
}

func countActiveLoanReservations(t *testing.T, loanID string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	var count int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM active_copy_loans WHERE loan_id = $1::uuid`, loanID).Scan(&count); err != nil {
		t.Fatalf("count active loan reservations: %v", err)
	}
	return count
}

func copyVersion(t *testing.T, copyID string) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	var version int64
	if err := conn.QueryRow(ctx, `SELECT version FROM copies WHERE copy_id = $1::uuid`, copyID).Scan(&version); err != nil {
		t.Fatalf("load copy version: %v", err)
	}
	return version
}

func mustString(t *testing.T, value any) string {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("expected string value, got %T (%v)", value, value)
	}
	return text
}

func erasePatronContactPath(patronID string, erasedAt time.Time) string {
	path := "/v1/patrons/" + patronID + "/contact"
	query := url.Values{}
	if !erasedAt.IsZero() {
		query.Set("erased_at", erasedAt.Format(time.RFC3339Nano))
	}
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return path
}
