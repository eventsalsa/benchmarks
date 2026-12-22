//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"
)

var testBaseTime = time.Date(2025, 1, 10, 9, 0, 0, 0, time.UTC)

func TestCheckoutAndReturnOnTimeScenario(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	mustRegisterCopy(t, copyID, "isbn-on-time", "On Time Return", 200, 5)

	checkoutAt := testBaseTime
	status, raw := doCheckoutCopy(t, patronAToken, flowCheckoutAndReturn, copyID, checkoutCopyBody{
		CheckoutRef:  "co-on-time",
		CheckedOutAt: &checkoutAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)
	checkedOut := decodeJSON[catalogEntryBody](t, raw)
	wantDue := testBaseTime.Add(5 * 24 * time.Hour)
	if checkedOut.Status != "checked_out" {
		t.Fatalf("checkout status = %q, want checked_out", checkedOut.Status)
	}
	if checkedOut.BorrowerPatronID != patronAID {
		t.Fatalf("checkout borrower = %q, want %q", checkedOut.BorrowerPatronID, patronAID)
	}
	if checkedOut.DueAt == nil || !checkedOut.DueAt.Equal(wantDue) {
		t.Fatalf("checkout dueAt = %v, want %v", checkedOut.DueAt, wantDue)
	}

	status, raw = doGetCatalogEntry(t, patronAToken, copyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+copyID, status, http.StatusOK, raw)
	got := decodeJSON[catalogEntryBody](t, raw)
	if got.Status != "checked_out" || got.BorrowerPatronID != patronAID || got.DueAt == nil || !got.DueAt.Equal(wantDue) {
		t.Fatalf("catalog after checkout = %+v, want checked_out borrowed by %s due %v", got, patronAID, wantDue)
	}

	returnAt := testBaseTime.Add(3 * 24 * time.Hour)
	status, raw = doReturnCopy(t, patronAToken, flowCheckoutAndReturn, copyID, returnCopyBody{
		ReturnRef:  "ret-on-time",
		ReturnedAt: &returnAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", status, http.StatusOK, raw)
	returned := decodeJSON[catalogEntryBody](t, raw)
	if returned.Status != "available" {
		t.Fatalf("return status = %q, want available", returned.Status)
	}
	if returned.BorrowerPatronID != "" || returned.DueAt != nil {
		t.Fatalf("return should clear borrower/dueAt, got %+v", returned)
	}

	status, raw = doListLateFees(t, patronAToken)
	expectStatus(t, http.MethodGet, "/v1/late-fees", status, http.StatusOK, raw)
	fees := decodeJSON[listLateFeesBody](t, raw)
	if len(fees.Fees) != 0 {
		t.Fatalf("on-time return assessed %d fee(s), want 0: %+v", len(fees.Fees), fees.Fees)
	}
}

func TestIdempotentNoopsScenario(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	mustRegisterCopy(t, copyID, "isbn-noop", "Noop Copy", 150, 4)

	status, raw := doRegisterCopy(t, librarianToken, flowIdempotentNoops, registerCopyBodyFor(copyID, "isbn-noop", "Noop Copy", 150, 4))
	expectStatus(t, http.MethodPost, "/v1/copies", status, http.StatusCreated, raw)
	if version := copyVersion(t, copyID); version != 1 {
		t.Fatalf("noop RegisterCopy version = %d, want 1", version)
	}
	if count := outboxRowCount(t); count != 1 {
		t.Fatalf("outbox rows after noop RegisterCopy = %d, want 1", count)
	}

	checkoutAt := testBaseTime
	mustCheckoutCopy(t, copyID, patronAToken, "co-noop", checkoutAt)
	if version := copyVersion(t, copyID); version != 2 {
		t.Fatalf("setup checkout version = %d, want 2", version)
	}
	status, raw = doCheckoutCopy(t, patronAToken, flowIdempotentNoops, copyID, checkoutCopyBody{
		CheckoutRef:  "co-noop",
		CheckedOutAt: &checkoutAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)
	noopCheckedOut := decodeJSON[catalogEntryBody](t, raw)
	if noopCheckedOut.Status != "checked_out" || noopCheckedOut.BorrowerPatronID != patronAID {
		t.Fatalf("noop checkout response = %+v", noopCheckedOut)
	}
	if version := copyVersion(t, copyID); version != 2 {
		t.Fatalf("noop CheckoutCopy version = %d, want 2", version)
	}

	returnAt := testBaseTime.Add(24 * time.Hour)
	mustReturnCopy(t, copyID, patronAToken, "ret-noop", returnAt)
	if version := copyVersion(t, copyID); version != 3 {
		t.Fatalf("setup return version = %d, want 3", version)
	}
	status, raw = doReturnCopy(t, patronAToken, flowIdempotentNoops, copyID, returnCopyBody{
		ReturnRef:  "ret-noop",
		ReturnedAt: &returnAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", status, http.StatusOK, raw)
	noopReturned := decodeJSON[catalogEntryBody](t, raw)
	if noopReturned.Status != "available" {
		t.Fatalf("noop return status = %q, want available", noopReturned.Status)
	}
	if version := copyVersion(t, copyID); version != 3 {
		t.Fatalf("noop ReturnCopy version = %d, want 3", version)
	}
}

func TestRejectionsScenario(t *testing.T) {
	resetDB(t)

	conflictCopyID := newUUID()
	mustRegisterCopy(t, conflictCopyID, "isbn-conflict", "Conflict Copy", 100, 3)

	checkedOutCopyID := newUUID()
	mustRegisterCopy(t, checkedOutCopyID, "isbn-unavailable", "Unavailable Copy", 100, 3)
	mustCheckoutCopy(t, checkedOutCopyID, patronAToken, "co-held", testBaseTime)
	versionBefore := copyVersion(t, checkedOutCopyID)

	status, raw := doRegisterCopy(t, librarianToken, flowRejections, registerCopyBodyFor(
		conflictCopyID, "isbn-conflict", "Different Title", 100, 3,
	))
	expectProblem(t, raw, http.StatusConflict, status, "copy_already_exists")

	checkoutAt := testBaseTime.Add(time.Hour)
	status, raw = doCheckoutCopy(t, patronBToken, flowRejections, checkedOutCopyID, checkoutCopyBody{
		CheckoutRef:  "co-second",
		CheckedOutAt: &checkoutAt,
	})
	expectProblem(t, raw, http.StatusConflict, status, "copy_unavailable")

	returnAt := testBaseTime.Add(2 * time.Hour)
	status, raw = doReturnCopy(t, patronBToken, flowRejections, checkedOutCopyID, returnCopyBody{
		ReturnRef:  "ret-wrong-patron",
		ReturnedAt: &returnAt,
	})
	expectProblem(t, raw, http.StatusConflict, status, "not_borrower")

	if versionAfter := copyVersion(t, checkedOutCopyID); versionAfter != versionBefore {
		t.Fatalf("rejected commands changed copy version from %d to %d", versionBefore, versionAfter)
	}
	status, raw = doGetCatalogEntry(t, librarianToken, checkedOutCopyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+checkedOutCopyID, status, http.StatusOK, raw)
	entry := decodeJSON[catalogEntryBody](t, raw)
	if entry.Status != "checked_out" || entry.BorrowerPatronID != patronAID {
		t.Fatalf("copy state after rejections = %+v, want still checked out by %s", entry, patronAID)
	}

	// Remaining domain refusals.
	status, raw = doCheckoutCopy(t, patronAToken, "", newUUID(), checkoutCopyBody{
		CheckoutRef:  "co-missing",
		CheckedOutAt: &checkoutAt,
	})
	expectProblem(t, raw, http.StatusNotFound, status, "copy_not_found")

	status, raw = doReturnCopy(t, patronAToken, "", newUUID(), returnCopyBody{
		ReturnRef:  "ret-missing",
		ReturnedAt: &returnAt,
	})
	expectProblem(t, raw, http.StatusNotFound, status, "copy_not_found")

	status, raw = doReturnCopy(t, patronAToken, "", conflictCopyID, returnCopyBody{
		ReturnRef:  "ret-not-checked-out",
		ReturnedAt: &returnAt,
	})
	expectProblem(t, raw, http.StatusConflict, status, "copy_not_checked_out")
}

func outboxRowCount(t *testing.T) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	if err := testApp.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages`).Scan(&count); err != nil {
		t.Fatalf("count outbox_messages: %v", err)
	}
	return count
}
