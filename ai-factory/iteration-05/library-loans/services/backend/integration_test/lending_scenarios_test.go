//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

const (
	checkoutAt = "2026-01-01T10:00:00Z"
	dueAt      = "2026-01-15T10:00:00Z"
	returnedAt = "2026-01-10T10:00:00Z"
)

func catalogBody(copyID string) map[string]string {
	return map[string]string{
		"copy_id":      copyID,
		"isbn":         "978-0-13-235088-4",
		"title":        "The Pragmatic Programmer",
		"cataloged_at": checkoutAt,
		"cataloged_by": "librarian-1",
	}
}

func checkoutBody(loanID, patronID string) map[string]string {
	return map[string]string{
		"loan_id":        loanID,
		"checked_out_at": checkoutAt,
		"due_at":         dueAt,
		"patron_id":      patronID,
	}
}

func returnBody(loanID, returnedBy, condition string) map[string]string {
	return map[string]string{
		"loan_id":     loanID,
		"condition":   condition,
		"returned_at": returnedAt,
		"returned_by": returnedBy,
	}
}

func catalogCopy(t *testing.T, baseURL, flowKey, copyID string) {
	t.Helper()
	status, body := postJSON(
		t, baseURL, "/v1/copies", "librarian", "librarian-1", flowKey, catalogBody(copyID),
	)
	if status != http.StatusCreated {
		t.Fatalf("catalog %q: status=%d body=%s", copyID, status, string(body))
	}
}

func checkoutCopy(t *testing.T, baseURL, flowKey, copyID, loanID, patronID string) {
	t.Helper()
	status, body := postJSON(
		t, baseURL, "/v1/copies/"+copyID+"/checkout", "patron", patronID, flowKey,
		checkoutBody(loanID, patronID),
	)
	if status != http.StatusOK {
		t.Fatalf("checkout %q loan %q: status=%d body=%s", copyID, loanID, status, string(body))
	}
}

func patronReturn(t *testing.T, baseURL, flowKey, copyID, loanID, patronID, condition string) (int, []byte) {
	t.Helper()
	return postJSON(
		t, baseURL, "/v1/copies/"+copyID+"/return", "patron", patronID, flowKey,
		returnBody(loanID, patronID, condition),
	)
}

func deskReturn(t *testing.T, baseURL, flowKey, copyID, loanID, returnedBy, condition string) {
	t.Helper()
	status, body := postJSON(
		t, baseURL, "/v1/copies/"+copyID+"/desk-return", "librarian", "librarian-1", flowKey,
		returnBody(loanID, returnedBy, condition),
	)
	if status != http.StatusOK {
		t.Fatalf("desk return %q loan %q: status=%d body=%s", copyID, loanID, status, string(body))
	}
}

func TestScenarioCatalogAndCheckout(t *testing.T) {
	resetDB(t)
	const (
		flowKey = "catalog-and-checkout"
		copyID  = "copy-catalog-and-checkout"
		loanID  = "loan-catalog-and-checkout"
	)

	catalogCopy(t, tracedServer.URL, flowKey, copyID)
	status, view, body := fetchCopy(t, tracedServer.URL, copyID)
	if status != http.StatusOK || view.Status != "available" || view.ActiveLoanID != "" || view.BorrowerID != "" {
		t.Fatalf("immediate read after catalog: status=%d view=%+v body=%s", status, view, string(body))
	}

	checkoutCopy(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1")
	status, view, body = fetchCopy(t, tracedServer.URL, copyID)
	if status != http.StatusOK || view.Status != "checked_out" || view.ActiveLoanID != loanID || view.BorrowerID != "patron-1" {
		t.Fatalf("immediate read after checkout: status=%d view=%+v body=%s", status, view, string(body))
	}
}

func TestScenarioReturnCopyGood(t *testing.T) {
	resetDB(t)
	const (
		flowKey = "return-copy-good"
		copyID  = "copy-return-good"
		loanID  = "loan-return-good"
	)

	catalogCopy(t, tracedServer.URL, flowKey, copyID)
	checkoutCopy(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1")
	status, body := patronReturn(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1", "good")
	if status != http.StatusOK {
		t.Fatalf("return good: status=%d body=%s", status, string(body))
	}
	view := waitForCopyStatus(t, tracedServer.URL, copyID, "available")
	if view.LastReturnCondition != "good" || view.QuarantineReason != "" {
		t.Fatalf("unexpected restocked view: %+v", view)
	}
	if view.ActiveLoanID != "" || view.BorrowerID != "" {
		t.Fatalf("active loan not cleared after return: %+v", view)
	}
}

func TestScenarioReturnCopyDamaged(t *testing.T) {
	resetDB(t)
	const (
		flowKey = "return-copy-damaged"
		copyID  = "copy-return-damaged"
		loanID  = "loan-return-damaged"
	)

	catalogCopy(t, tracedServer.URL, flowKey, copyID)
	checkoutCopy(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1")
	status, body := patronReturn(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1", "damaged")
	if status != http.StatusOK {
		t.Fatalf("return damaged: status=%d body=%s", status, string(body))
	}
	view := waitForCopyStatus(t, tracedServer.URL, copyID, "quarantined")
	if view.LastReturnCondition != "damaged" {
		t.Fatalf("unexpected last return condition: %+v", view)
	}
	if view.QuarantineReason != "damaged on return" {
		t.Fatalf("unexpected quarantine reason: %+v", view)
	}
}

func TestScenarioDeskReturnGood(t *testing.T) {
	resetDB(t)
	const (
		flowKey = "desk-return-good"
		copyID  = "copy-desk-return-good"
		loanID  = "loan-desk-return-good"
	)

	catalogCopy(t, tracedServer.URL, flowKey, copyID)
	checkoutCopy(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1")
	deskReturn(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1", "good")
	view := waitForCopyStatus(t, tracedServer.URL, copyID, "available")
	if view.LastReturnCondition != "good" {
		t.Fatalf("unexpected desk return view: %+v", view)
	}
}

func TestScenarioDuplicateReturnNoop(t *testing.T) {
	resetDB(t)
	const (
		flowKey = "duplicate-return-noop"
		copyID  = "copy-duplicate-return"
		loanID  = "loan-duplicate-return"
	)

	catalogCopy(t, tracedServer.URL, flowKey, copyID)
	checkoutCopy(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1")
	status, body := patronReturn(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1", "good")
	if status != http.StatusOK {
		t.Fatalf("first return: status=%d body=%s", status, string(body))
	}
	before := waitForCopyStatus(t, tracedServer.URL, copyID, "available")

	status, body = patronReturn(t, tracedServer.URL, flowKey, copyID, loanID, "patron-1", "good")
	if status != http.StatusOK {
		t.Fatalf("duplicate return: status=%d body=%s", status, string(body))
	}
	getStatus, after, raw := fetchCopy(t, tracedServer.URL, copyID)
	if getStatus != http.StatusOK {
		t.Fatalf("fetch after duplicate return: status=%d body=%s", getStatus, string(raw))
	}
	if after.Status != "available" || after.Version != before.Version {
		t.Fatalf("duplicate return mutated state: before=%+v after=%+v", before, after)
	}
}

func TestScenarioCheckoutUnavailableRejected(t *testing.T) {
	resetDB(t)
	const (
		flowKey = "checkout-unavailable-rejected"
		copyID  = "copy-checkout-unavailable"
	)

	catalogCopy(t, tracedServer.URL, flowKey, copyID)
	checkoutCopy(t, tracedServer.URL, flowKey, copyID, "loan-first", "patron-1")

	status, body := postJSON(
		t, tracedServer.URL, "/v1/copies/"+copyID+"/checkout", "patron", "patron-1", flowKey,
		checkoutBody("loan-second", "patron-1"),
	)
	if status != http.StatusConflict {
		t.Fatalf("unavailable checkout: status=%d body=%s", status, string(body))
	}
	view := waitForCopyStatus(t, tracedServer.URL, copyID, "checked_out")
	if view.ActiveLoanID != "loan-first" {
		t.Fatalf("rejected checkout changed active loan: %+v", view)
	}
}
