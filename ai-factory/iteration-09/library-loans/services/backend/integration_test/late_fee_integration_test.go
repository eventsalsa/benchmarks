//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLateFeeBoundaryAndCap(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	checkedOutAt := time.Date(2026, 5, 5, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Late Fee Patron", "late.fee@example.com", "+1 555 015 0000", checkedOutAt.Add(-48*time.Hour))

	cases := []struct {
		name       string
		returnedAt time.Time
		wantDays   int64
		wantCents  int64
	}{
		{name: "exactly-24h", returnedAt: dueAt.Add(24 * time.Hour), wantDays: 1, wantCents: 50},
		{name: "capped", returnedAt: dueAt.Add(41 * 24 * time.Hour), wantDays: 41, wantCents: 2000},
	}
	for _, tc := range cases {
		loanID := uuid.NewString()
		copyID := uuid.NewString()
		setupCopy(t, app, copyID, "Late Fee Copy "+tc.name, nil, checkedOutAt.Add(-24*time.Hour))
		setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

		status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
			"condition":   "intact",
			"returned_at": tc.returnedAt.Format(time.RFC3339Nano),
		})
		if status != 200 {
			t.Fatalf("%s: return status=%d body=%v", tc.name, status, body)
		}
		if mustInt(t, body["overdue_days"]) != tc.wantDays || mustInt(t, body["late_fee_cents"]) != tc.wantCents {
			t.Fatalf("%s: unexpected loan response %v", tc.name, body)
		}
		fee := waitLateFee(t, app, loanID, true)
		if mustInt(t, fee["overdue_days"]) != tc.wantDays || mustInt(t, fee["amount_cents"]) != tc.wantCents {
			t.Fatalf("%s: unexpected late fee %v", tc.name, fee)
		}
		waitCopyStatus(t, app, copyID, "available")
		audits := waitAuditCount(t, app, loanID, 1)
		audit := audits[0].(map[string]any)
		if mustInt(t, audit["overdue_days"]) != tc.wantDays || mustInt(t, audit["late_fee_cents"]) != tc.wantCents {
			t.Fatalf("%s: unexpected audit %v", tc.name, audit)
		}
	}
}
