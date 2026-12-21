//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	deliveryhttp "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

func TestRegisterAndCheckoutCopy(t *testing.T) {
	resetState(t)
	const flowKey = "register-and-checkout-copy"

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()

	res := registerCopy(t, copyID, "978-0-13-110362-7", "  The C Programming Language  ", flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("register status %d body %s", res.status, res.body)
	}

	librarianToken := tokenFor(t, uuid.NewString(), deliveryhttp.RoleLibrarian)
	entry, raw := fetchCopy(t, copyID, librarianToken)
	if raw.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", raw.status, raw.body)
	}
	if entry.GetCopyId() != copyID || entry.GetIsbn() != "9780131103627" || entry.GetTitle() != "The C Programming Language" {
		t.Fatalf("unexpected registered copy: %+v", entry)
	}
	if entry.GetStatus() != "available" || entry.GetCurrentLoanId() != "" || entry.GetDueAt() != "" {
		t.Fatalf("expected available copy without loan fields: %+v", entry)
	}
	rawMap := decodeBodyMap(t, raw.body)
	if _, ok := rawMap["copy_id"]; !ok {
		t.Fatalf("expected snake_case copy_id in protojson body: %s", raw.body)
	}
	if _, ok := rawMap["current_loan_id"]; !ok {
		t.Fatalf("expected unpopulated current_loan_id in protojson body: %s", raw.body)
	}

	res = checkoutCopy(t, copyID, loanID, patronID, 14, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("checkout status %d body %s", res.status, res.body)
	}

	entry, raw = fetchCopy(t, copyID, tokenFor(t, patronID, deliveryhttp.RolePatron))
	if raw.status != http.StatusOK {
		t.Fatalf("get copy after checkout status %d body %s", raw.status, raw.body)
	}
	wantDue := formatTime(baseClockTime.Add(14 * 24 * time.Hour))
	if entry.GetStatus() != "checked_out" ||
		entry.GetCurrentLoanId() != loanID ||
		entry.GetCurrentPatronId() != patronID ||
		entry.GetCheckedOutAt() != formatTime(baseClockTime) ||
		entry.GetDueAt() != wantDue {
		t.Fatalf("unexpected checked out copy: %+v", entry)
	}
}

func TestRegisterCopyDuplicateNoop(t *testing.T) {
	resetState(t)
	const flowKey = "register-copy-duplicate-noop"

	copyID := uuid.NewString()
	mustRegisterCopy(t, copyID, "0-13-110362-8", "The Go Programming Language")

	librarianToken := tokenFor(t, uuid.NewString(), deliveryhttp.RoleLibrarian)
	before, beforeRes := fetchCopy(t, copyID, librarianToken)
	if beforeRes.status != http.StatusOK {
		t.Fatalf("get copy before noop status %d body %s", beforeRes.status, beforeRes.body)
	}

	res := registerCopy(t, copyID, "0 13 110362 8", "  The Go Programming Language  ", flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("duplicate register status %d body %s", res.status, res.body)
	}

	after, afterRes := fetchCopy(t, copyID, librarianToken)
	if afterRes.status != http.StatusOK {
		t.Fatalf("get copy after noop status %d body %s", afterRes.status, afterRes.body)
	}
	if after.GetIsbn() != before.GetIsbn() ||
		after.GetTitle() != before.GetTitle() ||
		after.GetStatus() != "available" ||
		after.GetUpdatedAt() != before.GetUpdatedAt() {
		t.Fatalf("duplicate register mutated projection: before=%+v after=%+v", before, after)
	}
}

func TestRegisterCopyInvalidRejected(t *testing.T) {
	resetState(t)
	const flowKey = "register-copy-invalid-rejected"

	res := registerCopy(t, uuid.NewString(), "12345", "Invalid ISBN Copy", flowKey)
	if res.status != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid isbn, got %d body %s", res.status, res.body)
	}
	if !strings.Contains(string(res.body), "invalid isbn") {
		t.Fatalf("expected invalid isbn error, got %s", res.body)
	}
}

func TestCheckoutCopyDuplicateNoop(t *testing.T) {
	resetState(t)
	const flowKey = "checkout-copy-duplicate-noop"

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "The C Programming Language")
	mustCheckoutCopy(t, copyID, loanID, patronID, 5)

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	before, beforeRes := fetchCopy(t, copyID, patronToken)
	if beforeRes.status != http.StatusOK {
		t.Fatalf("get copy before noop status %d body %s", beforeRes.status, beforeRes.body)
	}

	res := checkoutCopy(t, copyID, loanID, patronID, 5, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("duplicate checkout status %d body %s", res.status, res.body)
	}

	after, afterRes := fetchCopy(t, copyID, patronToken)
	if afterRes.status != http.StatusOK {
		t.Fatalf("get copy after noop status %d body %s", afterRes.status, afterRes.body)
	}
	if after.GetStatus() != "checked_out" ||
		after.GetCurrentLoanId() != loanID ||
		after.GetCurrentPatronId() != patronID ||
		after.GetDueAt() != before.GetDueAt() ||
		after.GetUpdatedAt() != before.GetUpdatedAt() {
		t.Fatalf("duplicate checkout mutated projection: before=%+v after=%+v", before, after)
	}
}

func TestCheckoutCopyAlreadyLoanedRejected(t *testing.T) {
	resetState(t)
	const flowKey = "checkout-copy-already-loaned-rejected"

	copyID := uuid.NewString()
	firstLoanID := uuid.NewString()
	firstPatronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "The C Programming Language")
	mustCheckoutCopy(t, copyID, firstLoanID, firstPatronID, 3)

	secondLoanID := uuid.NewString()
	secondPatronID := uuid.NewString()
	res := checkoutCopy(t, copyID, secondLoanID, secondPatronID, 7, flowKey)
	if res.status != http.StatusConflict {
		t.Fatalf("expected 409 for already loaned copy, got %d body %s", res.status, res.body)
	}
	if !strings.Contains(string(res.body), "copy already checked out") {
		t.Fatalf("expected already checked out error, got %s", res.body)
	}

	entry, getRes := fetchCopy(t, copyID, tokenFor(t, secondPatronID, deliveryhttp.RolePatron))
	if getRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", getRes.status, getRes.body)
	}
	if entry.GetStatus() != "checked_out" ||
		entry.GetCurrentLoanId() != firstLoanID ||
		entry.GetCurrentPatronId() != firstPatronID {
		t.Fatalf("rejected checkout mutated copy: %+v", entry)
	}
}
