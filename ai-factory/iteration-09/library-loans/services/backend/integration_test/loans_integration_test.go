//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLoanCheckoutFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	base := time.Date(2026, 3, 5, 14, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Edsger Dijkstra", "edsger@example.com", "+31 20 123 4567", base.Add(-48*time.Hour))
	isbn := "978-0-201-89683-1"
	setupCopy(t, app, copyID, "A Discipline of Programming", &isbn, base.Add(-24*time.Hour))

	ctx := flowContext("loan-checkout")
	dueAt := base.Add(14 * 24 * time.Hour)
	status, body := app.requestJSON(ctx, "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        copyID,
		"patron_id":      patronID,
		"checked_out_at": base.Format(time.RFC3339Nano),
		"due_at":         dueAt.Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("checkout status=%d body=%v", status, body)
	}
	if body["loan_id"] != loanID || body["copy_id"] != copyID || body["patron_id"] != patronID || body["status"] != "active" {
		t.Fatalf("unexpected loan response: %v", body)
	}
	if body["returned_at"] != nil || body["condition"] != nil || body["overdue_days"] != nil || body["late_fee_cents"] != nil {
		t.Fatalf("active loan must have null return fields: %v", body)
	}
	waitCopyStatus(t, app, copyID, "on_loan")
}

func TestLoanCheckoutRejectedWhenCopyUnavailableFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	base := time.Date(2026, 3, 5, 14, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Barbara Liskov", "barbara@example.com", "+1 555 010 4000", base.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Data Abstraction and Hierarchy", nil, base.Add(-24*time.Hour))
	setupActiveLoan(t, app, uuid.NewString(), copyID, patronID, base, base.Add(14*24*time.Hour))

	ctx := flowContext("loan-checkout-rejected-when-copy-unavailable")
	status, body := app.requestJSON(ctx, "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        uuid.NewString(),
		"copy_id":        copyID,
		"patron_id":      patronID,
		"checked_out_at": base.Add(time.Hour).Format(time.RFC3339Nano),
		"due_at":         base.Add(14*24*time.Hour + time.Hour).Format(time.RFC3339Nano),
	})
	if status != 409 {
		t.Fatalf("expected 409 for unavailable copy, got %d body=%v", status, body)
	}
}

func TestLoanCheckoutRejectedForUnknownPatron(t *testing.T) {
	app := newTestApp(t)
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	base := time.Date(2026, 3, 5, 14, 0, 0, 0, time.UTC)
	setupCopy(t, app, copyID, "Unknown Patron Copy", nil, base.Add(-24*time.Hour))

	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        copyID,
		"patron_id":      uuid.NewString(),
		"checked_out_at": base.Format(time.RFC3339Nano),
		"due_at":         base.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 404 {
		t.Fatalf("expected 404 for unknown patron, got %d body=%v", status, body)
	}
	loanStatus, loanBody := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID, tokenLibrarian, nil)
	if loanStatus != 404 {
		t.Fatalf("rejected checkout must not create a loan: status=%d body=%v", loanStatus, loanBody)
	}
	waitCopyStatus(t, app, copyID, "available")
}

func TestLoanCheckoutRejectedForExistingLoanID(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	base := time.Date(2026, 3, 5, 14, 0, 0, 0, time.UTC)
	dueAt := base.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Existing Loan Patron", "existing.loan@example.com", "+1 555 010 9000", base.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Existing Loan Copy", nil, base.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, base, dueAt)

	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        copyID,
		"patron_id":      patronID,
		"checked_out_at": base.Add(time.Hour).Format(time.RFC3339Nano),
		"due_at":         dueAt.Add(time.Hour).Format(time.RFC3339Nano),
	})
	if status != 409 {
		t.Fatalf("expected 409 for existing loan id, got %d body=%v", status, body)
	}
	if body["message"] != "loan already exists" {
		t.Fatalf("expected loan already exists refusal, got body=%v", body)
	}
	waitCopyStatus(t, app, copyID, "on_loan")
}

func TestLoanCheckoutRejectedForInvalidDueDateFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	base := time.Date(2026, 3, 5, 14, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Donald Knuth", "donald@example.com", "+1 555 010 5000", base.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "The Art of Computer Programming", nil, base.Add(-24*time.Hour))

	ctx := flowContext("loan-checkout-rejected-for-invalid-due-date")
	status, body := app.requestJSON(ctx, "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        uuid.NewString(),
		"copy_id":        copyID,
		"patron_id":      patronID,
		"checked_out_at": base.Format(time.RFC3339Nano),
		"due_at":         base.Format(time.RFC3339Nano),
	})
	if status != 400 {
		t.Fatalf("expected 400 for due date equal to checkout, got %d body=%v", status, body)
	}
}
