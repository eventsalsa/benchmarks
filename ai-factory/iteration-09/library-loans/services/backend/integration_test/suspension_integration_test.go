//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type suspensionSetup struct {
	CopyID           string
	FirstLoanID      string
	SecondLoanID     string
	FirstReturnedAt  time.Time
	SecondReturnedAt time.Time
}

func setupSuspendedPatron(t *testing.T, app *testApp, patronID, fullName, email, phone string, base time.Time) suspensionSetup {
	t.Helper()
	copyID := uuid.NewString()
	firstLoanID := uuid.NewString()
	secondLoanID := uuid.NewString()
	setupPatron(t, app, patronID, fullName, email, phone, base.Add(-72*time.Hour))
	setupCopy(t, app, copyID, "Suspension Copy", nil, base.Add(-72*time.Hour))

	firstCheckedOut := base
	firstDue := base.Add(14 * 24 * time.Hour)
	firstReturned := firstDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, firstLoanID, copyID, patronID, firstCheckedOut, firstDue)
	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+firstLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": firstReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("first overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitLateFee(t, app, firstLoanID, true)
	waitAuditCount(t, app, firstLoanID, 1)

	secondCheckedOut := firstReturned.Add(time.Hour)
	secondDue := secondCheckedOut.Add(14 * 24 * time.Hour)
	secondReturned := secondDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, secondLoanID, copyID, patronID, secondCheckedOut, secondDue)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+secondLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": secondReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("second overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitLateFee(t, app, secondLoanID, true)
	waitAuditCount(t, app, secondLoanID, 1)
	waitPatronSuspension(t, app, patronID, true)

	return suspensionSetup{
		CopyID:           copyID,
		FirstLoanID:      firstLoanID,
		SecondLoanID:     secondLoanID,
		FirstReturnedAt:  firstReturned,
		SecondReturnedAt: secondReturned,
	}
}

func waitPatronSuspension(t *testing.T, app *testApp, patronID string, want bool) map[string]any {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var lastStatus int
	var last map[string]any
	for {
		status, body := app.requestJSON(context.Background(), "GET", "/v1/patrons/"+patronID, tokenLibrarian, nil)
		lastStatus, last = status, body
		suspended, _ := body["suspended"].(bool)
		if status == 200 && suspended == want {
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("patron %s suspended=%v not reached (last status=%d body=%v)", patronID, want, lastStatus, last)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func clearPatronSuspension(t *testing.T, app *testApp, ctx context.Context, patronID string, clearedAt time.Time) (int, []byte) {
	t.Helper()
	query := url.Values{}
	if !clearedAt.IsZero() {
		query.Set("cleared_at", clearedAt.Format(time.RFC3339Nano))
	}
	path := "/v1/patrons/" + patronID + "/suspension"
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return app.request(ctx, "DELETE", path, tokenLibrarian, nil)
}

func parseResponseTime(t *testing.T, value any, field string) time.Time {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("expected %s timestamp string, got %T (%v)", field, value, value)
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("parse %s timestamp %q: %v", field, text, err)
	}
	return parsed
}

func TestPatronSuspensionTriggeredByRepeatedLateFeesFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	firstLoanID := uuid.NewString()
	secondLoanID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Repeated Late Fees", "repeated.late@example.com", "+1 555 020 0001", base.Add(-72*time.Hour))
	setupCopy(t, app, copyID, "Repeated Late Fees Copy", nil, base.Add(-72*time.Hour))

	firstDue := base.Add(14 * 24 * time.Hour)
	firstReturned := firstDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, firstLoanID, copyID, patronID, base, firstDue)
	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+firstLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": firstReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("first overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitLateFee(t, app, firstLoanID, true)
	waitAuditCount(t, app, firstLoanID, 1)
	time.Sleep(300 * time.Millisecond)
	firstPatron := waitPatronSuspension(t, app, patronID, false)
	if firstPatron["suspended_at"] != nil {
		t.Fatalf("first late fee must leave suspended_at null: %v", firstPatron)
	}

	secondCheckedOut := firstReturned.Add(time.Hour)
	secondDue := secondCheckedOut.Add(14 * 24 * time.Hour)
	secondReturned := secondDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, secondLoanID, copyID, patronID, secondCheckedOut, secondDue)

	ctx := flowContext("patron-suspension-triggered-by-repeated-late-fees")
	status, body = app.requestJSON(ctx, "POST", "/v1/loans/"+secondLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": secondReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("second overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitLateFee(t, app, secondLoanID, true)
	waitAuditCount(t, app, secondLoanID, 1)
	patron := waitPatronSuspension(t, app, patronID, true)
	if patron["suspended"] != true || patron["suspended_at"] == nil {
		t.Fatalf("expected active suspension after second late fee: %v", patron)
	}
	if suspendedAt := parseResponseTime(t, patron["suspended_at"], "suspended_at"); !suspendedAt.Equal(secondReturned) {
		t.Fatalf("suspended_at=%s, want triggering assessed_at=%s", suspendedAt, secondReturned)
	}
}

func TestLoanCheckoutRejectedWhenPatronSuspendedFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, "Suspended Checkout", "suspended.checkout@example.com", "+1 555 020 0002", base)

	ctx := flowContext("loan-checkout-rejected-when-patron-suspended")
	loanID := uuid.NewString()
	checkedOutAt := setup.SecondReturnedAt.Add(time.Hour)
	status, body := app.requestJSON(ctx, "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        setup.CopyID,
		"patron_id":      patronID,
		"checked_out_at": checkedOutAt.Format(time.RFC3339Nano),
		"due_at":         checkedOutAt.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 409 {
		t.Fatalf("expected 409 for suspended patron checkout, got %d body=%v", status, body)
	}
	if body["message"] != "patron is suspended" {
		t.Fatalf("expected suspended refusal message, got %v", body)
	}
	if status, body := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID, tokenLibrarian, nil); status != 404 {
		t.Fatalf("rejected suspended checkout must not create a loan: status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, setup.CopyID, "available")
}

func TestPatronSuspensionClearedFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, "Cleared Suspension", "cleared.suspension@example.com", "+1 555 020 0003", base)

	clearAt := setup.SecondReturnedAt.Add(24 * time.Hour)
	ctx := flowContext("patron-suspension-cleared")
	status, body := clearPatronSuspension(t, app, ctx, patronID, clearAt)
	if status != 204 {
		t.Fatalf("clear suspension status=%d body=%s", status, body)
	}
	patron := waitPatronSuspension(t, app, patronID, false)
	if patron["suspended_at"] != nil {
		t.Fatalf("cleared patron must have null suspended_at: %v", patron)
	}
	status, body = clearPatronSuspension(t, app, context.Background(), patronID, clearAt.Add(time.Hour))
	if status != 204 {
		t.Fatalf("repeat clear suspension status=%d body=%s", status, body)
	}
}

func TestLoanCheckoutAfterSuspensionClearedFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, "Cleared Checkout", "cleared.checkout@example.com", "+1 555 020 0004", base)

	clearAt := setup.SecondReturnedAt.Add(24 * time.Hour)
	clearStatus, clearBody := clearPatronSuspension(t, app, context.Background(), patronID, clearAt)
	if clearStatus != 204 {
		t.Fatalf("setup clear suspension status=%d body=%s", clearStatus, clearBody)
	}
	waitPatronSuspension(t, app, patronID, false)

	ctx := flowContext("loan-checkout-after-suspension-cleared")
	loanID := uuid.NewString()
	checkedOutAt := clearAt.Add(time.Hour)
	status, body := app.requestJSON(ctx, "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        setup.CopyID,
		"patron_id":      patronID,
		"checked_out_at": checkedOutAt.Format(time.RFC3339Nano),
		"due_at":         checkedOutAt.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("checkout after clearing suspension status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, setup.CopyID, "on_loan")
}

func TestPatronSuspensionClearingResetsLateFeeBaseline(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, "Baseline Reset", "baseline.reset@example.com", "+1 555 020 0005", base)

	clearAt := setup.SecondReturnedAt.Add(24 * time.Hour)
	if status, body := clearPatronSuspension(t, app, context.Background(), patronID, clearAt); status != 204 {
		t.Fatalf("clear suspension status=%d body=%s", status, body)
	}
	waitPatronSuspension(t, app, patronID, false)

	thirdLoanID := uuid.NewString()
	thirdCheckedOut := clearAt.Add(time.Hour)
	thirdDue := thirdCheckedOut.Add(14 * 24 * time.Hour)
	thirdReturned := thirdDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, thirdLoanID, setup.CopyID, patronID, thirdCheckedOut, thirdDue)
	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+thirdLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": thirdReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("third overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, setup.CopyID, "available")
	waitLateFee(t, app, thirdLoanID, true)
	waitAuditCount(t, app, thirdLoanID, 1)
	time.Sleep(300 * time.Millisecond)
	if patron := waitPatronSuspension(t, app, patronID, false); patron["suspended"] != false {
		t.Fatalf("first late fee after clear must not re-suspend: %v", patron)
	}

	fourthLoanID := uuid.NewString()
	fourthCheckedOut := thirdReturned.Add(time.Hour)
	fourthDue := fourthCheckedOut.Add(14 * 24 * time.Hour)
	fourthReturned := fourthDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, fourthLoanID, setup.CopyID, patronID, fourthCheckedOut, fourthDue)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+fourthLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": fourthReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("fourth overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, setup.CopyID, "available")
	waitLateFee(t, app, fourthLoanID, true)
	waitAuditCount(t, app, fourthLoanID, 1)
	patron := waitPatronSuspension(t, app, patronID, true)
	if suspendedAt := parseResponseTime(t, patron["suspended_at"], "suspended_at"); !suspendedAt.Equal(fourthReturned) {
		t.Fatalf("re-suspension suspended_at=%s, want %s", suspendedAt, fourthReturned)
	}
}

func TestPatronSuspensionWindowOutsideLookbackDoesNotTrigger(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Window Boundary", "window.boundary@example.com", "+1 555 020 0006", base.Add(-180*24*time.Hour))
	setupCopy(t, app, copyID, "Window Boundary Copy", nil, base.Add(-180*24*time.Hour))

	firstLoanID := uuid.NewString()
	firstCheckedOut := base.Add(-20 * 24 * time.Hour)
	firstDue := base.Add(-6 * 24 * time.Hour)
	setupActiveLoan(t, app, firstLoanID, copyID, patronID, firstCheckedOut, firstDue)
	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+firstLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": base.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("first overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitLateFee(t, app, firstLoanID, true)
	waitAuditCount(t, app, firstLoanID, 1)

	secondLoanID := uuid.NewString()
	secondCheckedOut := base.Add(time.Hour)
	secondDue := secondCheckedOut.Add(14 * 24 * time.Hour)
	secondReturned := base.Add(91 * 24 * time.Hour)
	setupActiveLoan(t, app, secondLoanID, copyID, patronID, secondCheckedOut, secondDue)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+secondLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": secondReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("second overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitLateFee(t, app, secondLoanID, true)
	waitAuditCount(t, app, secondLoanID, 1)
	time.Sleep(300 * time.Millisecond)
	if patron := waitPatronSuspension(t, app, patronID, false); patron["suspended"] != false {
		t.Fatalf("late fee outside the 90-day window must not count toward suspension: %v", patron)
	}
}

func TestSuspendedPatronSurvivesContactErasureAndCanBeCleared(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	fullName := "Erased Suspended Patron"
	email := "erased.suspended@example.com"
	phone := "+1 555 020 0007"
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, fullName, email, phone, base)

	erasedAt := setup.SecondReturnedAt.Add(time.Hour)
	status, body := app.requestJSON(context.Background(), "DELETE", erasePatronContactPath(patronID, erasedAt), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("erase contact status=%d body=%s", status, body)
	}
	patron := waitPatronSuspension(t, app, patronID, true)
	if patron["contact_erased"] != true || patron["suspended"] != true || patron["suspended_at"] == nil {
		t.Fatalf("erasure must preserve suspension state: %v", patron)
	}
	if suspendedAt := parseResponseTime(t, patron["suspended_at"], "suspended_at"); !suspendedAt.Equal(setup.SecondReturnedAt) {
		t.Fatalf("suspended_at changed after erasure: %s", suspendedAt)
	}

	ctx := context.Background()
	loanID := uuid.NewString()
	checkedOutAt := setup.SecondReturnedAt.Add(time.Hour)
	status, body = app.requestJSON(ctx, "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        loanID,
		"copy_id":        setup.CopyID,
		"patron_id":      patronID,
		"checked_out_at": checkedOutAt.Format(time.RFC3339Nano),
		"due_at":         checkedOutAt.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 409 {
		t.Fatalf("erased suspended patron checkout status=%d body=%v", status, body)
	}

	clearAt := setup.SecondReturnedAt.Add(24 * time.Hour)
	if status, body := clearPatronSuspension(t, app, ctx, patronID, clearAt); status != 204 {
		t.Fatalf("clear suspension after erasure status=%d body=%s", status, body)
	}
	patron = waitPatronSuspension(t, app, patronID, false)
	if patron["contact_erased"] != true || patron["suspended_at"] != nil {
		t.Fatalf("unexpected patron after clearing erased hold: %v", patron)
	}

	assertNoSuspensionOutboxOrContactPII(t, fullName, email, phone)
}

func TestImmediateReturnAfterCheckoutTransitionsCopyCorrectly(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Immediate Return", "immediate.return@example.com", "+1 555 020 0011", base.Add(-72*time.Hour))
	cases := []struct {
		condition string
		wantCopy  string
	}{
		{condition: "intact", wantCopy: "available"},
		{condition: "damaged", wantCopy: "quarantined"},
	}
	for iteration := 0; iteration < 4; iteration++ {
		for _, tc := range cases {
			copyID := uuid.NewString()
			loanID := uuid.NewString()
			checkedOutAt := base.Add(time.Duration(iteration*2) * time.Hour)
			setupCopy(t, app, copyID, "Immediate Return Copy", nil, base.Add(-72*time.Hour))
			status, body := app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
				"loan_id":        loanID,
				"copy_id":        copyID,
				"patron_id":      patronID,
				"checked_out_at": checkedOutAt.Format(time.RFC3339Nano),
				"due_at":         checkedOutAt.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
			})
			if status != 201 {
				t.Fatalf("iteration %d checkout status=%d body=%v", iteration, status, body)
			}
			status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
				"condition":   tc.condition,
				"returned_at": checkedOutAt.Add(time.Hour).Format(time.RFC3339Nano),
			})
			if status != 200 {
				t.Fatalf("iteration %d immediate return status=%d body=%v", iteration, status, body)
			}
			waitCopyStatus(t, app, copyID, tc.wantCopy)
			loanStatus, loan := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID, tokenLibrarian, nil)
			if loanStatus != 200 || loan["status"] != "returned" {
				t.Fatalf("iteration %d loan after immediate return: status=%d body=%v", iteration, loanStatus, loan)
			}
			if got := countActiveLoanReservations(t, loanID); got != 0 {
				t.Fatalf("iteration %d immediate return left %d active loan reservations", iteration, got)
			}
		}
	}
}

func TestExistingLoanReturnAllowedWhilePatronSuspended(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	activeCopyID := uuid.NewString()
	activeLoanID := uuid.NewString()
	feeCopyID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setupPatron(t, app, patronID, "Suspended Existing Loan", "suspended.existing@example.com", "+1 555 020 0012", base.Add(-72*time.Hour))
	setupCopy(t, app, activeCopyID, "Suspended Active Copy", nil, base.Add(-72*time.Hour))
	setupCopy(t, app, feeCopyID, "Suspended Fee Copy", nil, base.Add(-72*time.Hour))
	activeCheckedOut := base
	activeDue := base.Add(30 * 24 * time.Hour)
	setupActiveLoan(t, app, activeLoanID, activeCopyID, patronID, activeCheckedOut, activeDue)

	firstLoanID := uuid.NewString()
	firstDue := base.Add(14 * 24 * time.Hour)
	firstReturned := firstDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, firstLoanID, feeCopyID, patronID, base, firstDue)
	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+firstLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": firstReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("first overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, feeCopyID, "available")
	waitLateFee(t, app, firstLoanID, true)
	waitAuditCount(t, app, firstLoanID, 1)

	secondLoanID := uuid.NewString()
	secondCheckedOut := firstReturned.Add(time.Hour)
	secondDue := secondCheckedOut.Add(14 * 24 * time.Hour)
	secondReturned := secondDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, secondLoanID, feeCopyID, patronID, secondCheckedOut, secondDue)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+secondLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": secondReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("second overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, feeCopyID, "available")
	waitLateFee(t, app, secondLoanID, true)
	waitAuditCount(t, app, secondLoanID, 1)
	waitPatronSuspension(t, app, patronID, true)

	returnedAt := activeCheckedOut.Add(time.Hour)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+activeLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": returnedAt.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("existing loan return while suspended status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, activeCopyID, "available")
	waitAuditCount(t, app, activeLoanID, 1)
	patron := waitPatronSuspension(t, app, patronID, true)
	if patron["suspended"] != true {
		t.Fatalf("existing loan return must not clear suspension: %v", patron)
	}
}

func TestPatronSuspensionBaselineSurvivesContactErasure(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, "Erased Baseline", "erased.baseline@example.com", "+1 555 020 0013", base)

	clearAt := setup.SecondReturnedAt.Add(24 * time.Hour)
	if status, body := clearPatronSuspension(t, app, context.Background(), patronID, clearAt); status != 204 {
		t.Fatalf("clear suspension status=%d body=%s", status, body)
	}
	waitPatronSuspension(t, app, patronID, false)

	erasedAt := clearAt.Add(time.Hour)
	status, body := app.requestJSON(context.Background(), "DELETE", erasePatronContactPath(patronID, erasedAt), tokenLibrarian, nil)
	if status != 204 {
		t.Fatalf("erase contact status=%d body=%s", status, body)
	}
	patron := waitPatronSuspension(t, app, patronID, false)
	if patron["contact_erased"] != true || patron["suspended"] != false {
		t.Fatalf("unexpected patron after erasing cleared contact: %v", patron)
	}

	thirdLoanID := uuid.NewString()
	thirdCheckedOut := erasedAt.Add(time.Hour)
	thirdDue := thirdCheckedOut.Add(14 * 24 * time.Hour)
	thirdReturned := thirdDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, thirdLoanID, setup.CopyID, patronID, thirdCheckedOut, thirdDue)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+thirdLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": thirdReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("third overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, setup.CopyID, "available")
	waitLateFee(t, app, thirdLoanID, true)
	waitAuditCount(t, app, thirdLoanID, 1)
	time.Sleep(300 * time.Millisecond)
	if patron := waitPatronSuspension(t, app, patronID, false); patron["suspended"] != false {
		t.Fatalf("first late fee after erased baseline must not re-suspend: %v", patron)
	}

	fourthLoanID := uuid.NewString()
	fourthCheckedOut := thirdReturned.Add(time.Hour)
	fourthDue := fourthCheckedOut.Add(14 * 24 * time.Hour)
	fourthReturned := fourthDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, fourthLoanID, setup.CopyID, patronID, fourthCheckedOut, fourthDue)
	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans/"+fourthLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": fourthReturned.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("fourth overdue return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, setup.CopyID, "available")
	waitLateFee(t, app, fourthLoanID, true)
	waitAuditCount(t, app, fourthLoanID, 1)
	patron = waitPatronSuspension(t, app, patronID, true)
	if patron["contact_erased"] != true {
		t.Fatalf("erasure must persist through re-suspension: %v", patron)
	}
	if suspendedAt := parseResponseTime(t, patron["suspended_at"], "suspended_at"); !suspendedAt.Equal(fourthReturned) {
		t.Fatalf("re-suspension suspended_at=%s, want %s", suspendedAt, fourthReturned)
	}
}

func TestSuspensionPreservesAndAllowsContactUpdates(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	fullName := "Contact Preserving Suspension"
	email := "contact.preserve@example.com"
	phone := "+1 555 020 0009"
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, fullName, email, phone, base)

	patron := waitPatronSuspension(t, app, patronID, true)
	if patron["full_name"] != fullName || patron["email"] != email || patron["phone"] != phone {
		t.Fatalf("suspension must preserve contact details: %v", patron)
	}
	status, lookup := app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape(email), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("email lookup while suspended status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 1 {
		t.Fatalf("suspended patron must remain lookupable by email, got %v", lookup)
	}

	updatedEmail := "contact.updated@example.com"
	updatedPhone := "+1 555 020 0010"
	updatedAt := setup.SecondReturnedAt.Add(time.Hour)
	status, body := app.requestJSON(context.Background(), "PUT", "/v1/patrons/"+patronID+"/contact", tokenLibrarian, map[string]any{
		"email":      updatedEmail,
		"phone":      updatedPhone,
		"updated_at": updatedAt.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("contact update while suspended status=%d body=%v", status, body)
	}
	patron = waitPatronSuspension(t, app, patronID, true)
	if patron["email"] != updatedEmail || patron["phone"] != updatedPhone {
		t.Fatalf("contact update while suspended not persisted: %v", patron)
	}
	status, lookup = app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape(email), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("old email lookup while suspended status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 0 {
		t.Fatalf("old email must stop matching after contact update, got %v", lookup)
	}
	status, lookup = app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape(updatedEmail), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("updated email lookup while suspended status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 1 {
		t.Fatalf("updated email must match while suspended, got %v", lookup)
	}

	clearAt := updatedAt.Add(time.Hour)
	if status, body := clearPatronSuspension(t, app, context.Background(), patronID, clearAt); status != 204 {
		t.Fatalf("clear suspension status=%d body=%s", status, body)
	}
	patron = waitPatronSuspension(t, app, patronID, false)
	if patron["email"] != updatedEmail || patron["phone"] != updatedPhone {
		t.Fatalf("clearing suspension must preserve updated contact: %v", patron)
	}
	status, lookup = app.requestJSON(context.Background(), "GET", "/v1/patrons?email="+url.QueryEscape(updatedEmail), tokenLibrarian, nil)
	if status != 200 {
		t.Fatalf("updated email lookup after clear status=%d body=%v", status, lookup)
	}
	if items, _ := lookup["items"].([]any); len(items) != 1 {
		t.Fatalf("updated email must remain lookupable after clearing suspension, got %v", lookup)
	}
}

func assertNoSuspensionOutboxOrContactPII(t *testing.T, fullName, email, phone string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `SELECT payload, metadata::text FROM outbox_messages`)
	if err != nil {
		t.Fatalf("query outbox rows: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		var metadata string
		if err := rows.Scan(&payload, &metadata); err != nil {
			t.Fatalf("scan outbox row: %v", err)
		}
		var envelope struct {
			DestinationTopic string            `json:"destination_topic"`
			Metadata         map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(payload, &envelope); err != nil {
			t.Fatalf("decode outbox envelope: %v", err)
		}
		if strings.Contains(envelope.DestinationTopic, "PatronSuspended") || strings.Contains(envelope.DestinationTopic, "PatronSuspensionCleared") {
			t.Fatalf("suspension event must not be written to outbox: %s", envelope.DestinationTopic)
		}
		for _, value := range envelope.Metadata {
			if value == "PatronSuspended" || value == "PatronSuspensionCleared" {
				t.Fatalf("suspension event must not be written to outbox: %s", value)
			}
		}
		for _, forbidden := range []string{fullName, email, phone} {
			if bytes.Contains(payload, []byte(forbidden)) || strings.Contains(metadata, forbidden) {
				t.Fatalf("outbox row leaked patron contact data %q", forbidden)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate outbox rows: %v", err)
	}
}

func TestDuplicateLateFeeAssessedDeliveryRemainsIdempotent(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	setup := setupSuspendedPatron(t, app, patronID, "Duplicate Suspension", "duplicate.suspension@example.com", "+1 555 020 0008", base)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	var totalBefore int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages`).Scan(&totalBefore); err != nil {
		t.Fatalf("count outbox rows before duplicate: %v", err)
	}
	var originalUUID string
	if err := conn.QueryRow(ctx, `
		SELECT uuid FROM outbox_messages
		WHERE convert_from(payload, 'UTF8')::json->>'destination_topic' = 'lending.internal.LateFeeAssessed'
		ORDER BY "offset" DESC LIMIT 1`,
	).Scan(&originalUUID); err != nil {
		t.Fatalf("find LateFeeAssessed outbox row: %v", err)
	}
	duplicateUUID := uuid.NewString()
	var duplicateTx string
	if err := conn.QueryRow(ctx, `
		INSERT INTO outbox_messages (uuid, payload, metadata, transaction_id)
		SELECT $1, payload, metadata, pg_current_xact_id()
		FROM outbox_messages WHERE uuid = $2
		RETURNING transaction_id::text`, duplicateUUID, originalUUID,
	).Scan(&duplicateTx); err != nil {
		t.Fatalf("duplicate LateFeeAssessed outbox row: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var consumed bool
		if err := conn.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM outbox_offsets
				WHERE consumer_group = 'lending.outbox_forwarder'
				  AND last_processed_transaction_id >= $1::xid8
			)`, duplicateTx,
		).Scan(&consumed); err != nil {
			t.Fatalf("check outbox offset: %v", err)
		}
		if consumed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("duplicate LateFeeAssessed outbox row was not forwarded")
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond)

	patron := waitPatronSuspension(t, app, patronID, true)
	if suspendedAt := parseResponseTime(t, patron["suspended_at"], "suspended_at"); !suspendedAt.Equal(setup.SecondReturnedAt) {
		t.Fatalf("duplicate LateFeeAssessed changed suspended_at: %s", suspendedAt)
	}
	var totalAfter int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages`).Scan(&totalAfter); err != nil {
		t.Fatalf("count outbox rows after duplicate: %v", err)
	}
	if totalAfter != totalBefore+1 {
		t.Fatalf("duplicate LateFeeAssessed must not emit additional outbox rows: before=%d after=%d", totalBefore, totalAfter)
	}
}

type suspensionOutcome struct {
	FirstReturnStatus      int
	FirstOverdueDays       int64
	FirstFeeCents          int64
	FirstAudit             string
	SuspendedAfterFirst    bool
	SecondReturnStatus     int
	SecondOverdueDays      int64
	SecondFeeCents         int64
	SecondAudit            string
	SuspendedAfterSecond   bool
	SuspendedAt            string
	RejectedCheckoutStatus int
	RejectedMessage        string
	ClearStatus            int
	SuspendedAfterClear    bool
	SuspendedAtAfterClear  string
	CheckoutAfterClear     int
	FinalLoanStatus        string
	OutboxSequence         []string
}

func TestPatronSuspensionWorkflowDeterministicAcrossRepeatedRuns(t *testing.T) {
	app := newTestApp(t)
	base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	var outcomes []suspensionOutcome
	var outboxOffset int64
	for iteration := 0; iteration < 3; iteration++ {
		nextOffset, outcome := runSuspensionDeterminismIteration(t, app, base, iteration, outboxOffset)
		outcomes = append(outcomes, outcome)
		outboxOffset = nextOffset
	}
	for i := 1; i < len(outcomes); i++ {
		if !reflect.DeepEqual(outcomes[i], outcomes[0]) {
			t.Fatalf("suspension workflow run %d differed from run 0:\nrun0=%+v\nrun%d=%+v", i, outcomes[0], i, outcomes[i])
		}
	}
}

func runSuspensionDeterminismIteration(t *testing.T, app *testApp, base time.Time, iteration int, outboxOffset int64) (int64, suspensionOutcome) {
	t.Helper()
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	firstLoanID := uuid.NewString()
	secondLoanID := uuid.NewString()
	email := fmt.Sprintf("determinism.%d.%s@example.com", iteration, patronID)
	phone := fmt.Sprintf("+1 555 020 %04d", 1000+iteration)
	setupPatron(t, app, patronID, "Determinism Patron", email, phone, base.Add(-72*time.Hour))
	setupCopy(t, app, copyID, "Determinism Copy", nil, base.Add(-72*time.Hour))

	firstDue := base.Add(14 * 24 * time.Hour)
	firstReturned := firstDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, firstLoanID, copyID, patronID, base, firstDue)
	firstStatus, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+firstLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": firstReturned.Format(time.RFC3339Nano),
	})
	if firstStatus != 200 {
		t.Fatalf("iteration %d first return status=%d body=%v", iteration, firstStatus, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	firstFee := waitLateFee(t, app, firstLoanID, true)
	firstAudits := waitAuditCount(t, app, firstLoanID, 1)
	time.Sleep(300 * time.Millisecond)
	patronAfterFirst := waitPatronSuspension(t, app, patronID, false)

	secondCheckedOut := firstReturned.Add(time.Hour)
	secondDue := secondCheckedOut.Add(14 * 24 * time.Hour)
	secondReturned := secondDue.Add(25 * time.Hour)
	setupActiveLoan(t, app, secondLoanID, copyID, patronID, secondCheckedOut, secondDue)
	secondStatus, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+secondLoanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "damaged",
		"returned_at": secondReturned.Format(time.RFC3339Nano),
	})
	if secondStatus != 200 {
		t.Fatalf("iteration %d second return status=%d body=%v", iteration, secondStatus, body)
	}
	waitCopyStatus(t, app, copyID, "quarantined")
	secondFee := waitLateFee(t, app, secondLoanID, true)
	secondAudits := waitAuditCount(t, app, secondLoanID, 1)
	patronAfterSecond := waitPatronSuspension(t, app, patronID, true)

	// The second copy is still available for the rejected suspended checkout.
	availableCopyID := uuid.NewString()
	setupCopy(t, app, availableCopyID, "Determinism Available Copy", nil, base.Add(-72*time.Hour))
	rejectedLoanID := uuid.NewString()
	checkedOutAt := secondReturned.Add(time.Hour)
	rejectedStatus, rejectedBody := app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        rejectedLoanID,
		"copy_id":        availableCopyID,
		"patron_id":      patronID,
		"checked_out_at": checkedOutAt.Format(time.RFC3339Nano),
		"due_at":         checkedOutAt.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if rejectedStatus != 409 {
		t.Fatalf("iteration %d suspended checkout status=%d body=%v", iteration, rejectedStatus, rejectedBody)
	}

	clearAt := secondReturned.Add(24 * time.Hour)
	clearStatus, clearBody := clearPatronSuspension(t, app, context.Background(), patronID, clearAt)
	if clearStatus != 204 {
		t.Fatalf("iteration %d clear status=%d body=%s", iteration, clearStatus, clearBody)
	}
	patronAfterClear := waitPatronSuspension(t, app, patronID, false)

	finalLoanID := uuid.NewString()
	finalCheckedOut := clearAt.Add(time.Hour)
	finalStatus, finalBody := app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        finalLoanID,
		"copy_id":        availableCopyID,
		"patron_id":      patronID,
		"checked_out_at": finalCheckedOut.Format(time.RFC3339Nano),
		"due_at":         finalCheckedOut.Add(14 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if finalStatus != 201 {
		t.Fatalf("iteration %d checkout after clear status=%d body=%v", iteration, finalStatus, finalBody)
	}
	waitCopyStatus(t, app, availableCopyID, "on_loan")

	nextOffset, outboxSequence := outboxSequenceAfter(t, outboxOffset)
	suspendedAt := ""
	if patronAfterSecond["suspended_at"] != nil {
		suspendedAt = parseResponseTime(t, patronAfterSecond["suspended_at"], "suspended_at").Format(time.RFC3339Nano)
	}
	suspendedAtAfterClear := ""
	if patronAfterClear["suspended_at"] != nil {
		suspendedAtAfterClear = parseResponseTime(t, patronAfterClear["suspended_at"], "suspended_at").Format(time.RFC3339Nano)
	}
	return nextOffset, suspensionOutcome{
		FirstReturnStatus:      firstStatus,
		FirstOverdueDays:       mustInt(t, firstFee["overdue_days"]),
		FirstFeeCents:          mustInt(t, firstFee["amount_cents"]),
		FirstAudit:             auditFact(t, firstAudits[0]),
		SuspendedAfterFirst:    patronAfterFirst["suspended"] == true,
		SecondReturnStatus:     secondStatus,
		SecondOverdueDays:      mustInt(t, secondFee["overdue_days"]),
		SecondFeeCents:         mustInt(t, secondFee["amount_cents"]),
		SecondAudit:            auditFact(t, secondAudits[0]),
		SuspendedAfterSecond:   patronAfterSecond["suspended"] == true,
		SuspendedAt:            suspendedAt,
		RejectedCheckoutStatus: rejectedStatus,
		RejectedMessage:        mustString(t, rejectedBody["message"]),
		ClearStatus:            clearStatus,
		SuspendedAfterClear:    patronAfterClear["suspended"] == true,
		SuspendedAtAfterClear:  suspendedAtAfterClear,
		CheckoutAfterClear:     finalStatus,
		FinalLoanStatus:        mustString(t, finalBody["status"]),
		OutboxSequence:         outboxSequence,
	}
}

func auditFact(t *testing.T, value any) string {
	t.Helper()
	entry, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected audit entry object, got %T (%v)", value, value)
	}
	return fmt.Sprintf("%s|%d|%d|%s",
		mustString(t, entry["condition"]),
		mustInt(t, entry["overdue_days"]),
		mustInt(t, entry["late_fee_cents"]),
		parseResponseTime(t, entry["returned_at"], "returned_at").Format(time.RFC3339Nano),
	)
}

func outboxSequenceAfter(t *testing.T, afterOffset int64) (int64, []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `
		SELECT "offset", payload FROM outbox_messages
		WHERE "offset" > $1 ORDER BY "offset"`, afterOffset,
	)
	if err != nil {
		t.Fatalf("query outbox sequence: %v", err)
	}
	defer rows.Close()
	var nextOffset int64 = afterOffset
	var sequence []string
	for rows.Next() {
		var offset int64
		var payload []byte
		if err := rows.Scan(&offset, &payload); err != nil {
			t.Fatalf("scan outbox sequence row: %v", err)
		}
		var envelope struct {
			DestinationTopic string            `json:"destination_topic"`
			Metadata         map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(payload, &envelope); err != nil {
			t.Fatalf("decode outbox envelope: %v", err)
		}
		if envelope.Metadata[messaging.MetaKind] == "" || envelope.Metadata[messaging.MetaScope] == "" ||
			envelope.Metadata[messaging.MetaType] == "" || envelope.Metadata[messaging.MetaContentType] == "" {
			t.Fatalf("outbox row %d missing canonical metadata: %v", offset, envelope.Metadata)
		}
		sequence = append(sequence, fmt.Sprintf("%s|%s|%s|%s|%s",
			envelope.DestinationTopic,
			envelope.Metadata[messaging.MetaKind],
			envelope.Metadata[messaging.MetaScope],
			envelope.Metadata[messaging.MetaType],
			envelope.Metadata[messaging.MetaContentType],
		))
		if offset > nextOffset {
			nextOffset = offset
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate outbox sequence: %v", err)
	}
	return nextOffset, sequence
}
