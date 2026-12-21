//go:build integration

package integrationtest

import (
	"net/http"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
	httpdelivery "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

const (
	registeredAtStr = "2026-01-10T09:00:00Z"
	checkedOutAtStr = "2026-01-10T10:00:00Z"
	dueAtStr        = "2026-01-12T10:00:00Z"
)

func registerCopyBody(copyID string) map[string]any {
	return map[string]any{
		"copy_id":       copyID,
		"title":         "Dune",
		"isbn":          "9780441013593",
		"registered_at": registeredAtStr,
	}
}

func checkoutCopyBody(loanID, patronID, checkedOutAt, dueAt string) map[string]any {
	return map[string]any{
		"loan_id":        loanID,
		"patron_id":      patronID,
		"checked_out_at": checkedOutAt,
		"due_at":         dueAt,
	}
}

func returnCopyBody(loanID, returnedAt string) map[string]any {
	return map[string]any{
		"loan_id":     loanID,
		"returned_at": returnedAt,
	}
}

func awaitCatalogCopy(
	t *testing.T,
	copyID string,
	predicate func(*queries.CatalogCopyView) bool,
) *queries.CatalogCopyView {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var lastView *queries.CatalogCopyView
	var lastStatus int
	for {
		resp, body := authedRequest(
			t, http.MethodGet, "/v1/copies/"+copyID,
			httpdelivery.RoleLibrarian, "lib-1", "", nil,
		)
		lastStatus = resp.StatusCode
		if resp.StatusCode == http.StatusOK {
			view := &queries.CatalogCopyView{}
			if err := protojson.Unmarshal(body, view); err != nil {
				t.Fatalf("decode catalog copy %s: %v (body: %s)", copyID, err, string(body))
			}
			lastView = view
			if predicate(view) {
				return view
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("catalog copy %s did not converge (status=%d view=%+v)", copyID, lastStatus, lastView)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func awaitLateFee(
	t *testing.T,
	loanID string,
	predicate func(*queries.LateFeeView) bool,
) *queries.LateFeeView {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var lastView *queries.LateFeeView
	var lastStatus int
	for {
		resp, body := authedRequest(
			t, http.MethodGet, "/v1/late-fees/"+loanID,
			httpdelivery.RolePatron, "patron-1", "", nil,
		)
		lastStatus = resp.StatusCode
		if resp.StatusCode == http.StatusOK {
			view := &queries.LateFeeView{}
			if err := protojson.Unmarshal(body, view); err != nil {
				t.Fatalf("decode late fee %s: %v (body: %s)", loanID, err, string(body))
			}
			lastView = view
			if predicate(view) {
				return view
			}
		} else if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("unexpected late fee status %d: %s", resp.StatusCode, string(body))
		}
		if time.Now().After(deadline) {
			t.Fatalf("late fee %s did not converge (status=%d view=%+v)", loanID, lastStatus, lastView)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestScenarioCheckoutAndReturnOnTime(t *testing.T) {
	resetDB(t)
	flowKey := "checkout-and-return-on-time"
	copyID := "copy-on-time"
	loanID := "loan-on-time"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", flowKey, registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", flowKey,
		checkoutCopyBody(loanID, "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	returnBody := returnCopyBody(loanID, dueAtStr)
	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey, returnBody,
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey, returnBody,
	)
	expectStatus(t, resp, body, http.StatusOK)

	view := awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "available" &&
			v.GetTitle() == "Dune" &&
			v.GetIsbn() == "9780441013593" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetLastReturnedAt() == dueAtStr
	})
	if view.GetDueAt() != "" {
		t.Fatalf("expected cleared due_at, got %q", view.GetDueAt())
	}

	resp, body = authedRequest(
		t, http.MethodGet, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", nil,
	)
	expectStatus(t, resp, body, http.StatusOK)
	list := &queries.CatalogCopyList{}
	if err := protojson.Unmarshal(body, list); err != nil {
		t.Fatalf("decode catalog list: %v", err)
	}
	if len(list.GetCopies()) != 1 || list.GetCopies()[0].GetCopyId() != copyID {
		t.Fatalf("unexpected catalog list: %+v", list.GetCopies())
	}

	resp, body = authedRequest(
		t, http.MethodGet, "/v1/late-fees",
		httpdelivery.RolePatron, "patron-1", "", nil,
	)
	expectStatus(t, resp, body, http.StatusOK)
	fees := &queries.LateFeeList{}
	if err := protojson.Unmarshal(body, fees); err != nil {
		t.Fatalf("decode late fee list: %v", err)
	}
	if len(fees.GetLateFees()) != 0 {
		t.Fatalf("expected no late fees for on-time return, got %+v", fees.GetLateFees())
	}
}

func TestScenarioCheckoutAndReturnOverdue(t *testing.T) {
	resetDB(t)
	flowKey := "checkout-and-return-overdue"
	copyID := "copy-overdue"
	loanID := "loan-overdue"
	returnedAtStr := "2026-01-13T11:00:00Z"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", flowKey, registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", flowKey,
		checkoutCopyBody(loanID, "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	returnBody := returnCopyBody(loanID, returnedAtStr)
	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey, returnBody,
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey, returnBody,
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "available" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetLastReturnedAt() == returnedAtStr
	})

	fee := awaitLateFee(t, loanID, func(v *queries.LateFeeView) bool {
		return v.GetDaysOverdue() == 2 &&
			v.GetAmountCents() == 300 &&
			v.GetCopyId() == copyID &&
			v.GetPatronId() == "patron-1" &&
			v.GetAssessedAt() == returnedAtStr
	})
	if fee.GetLoanId() != loanID {
		t.Fatalf("unexpected late fee loan id: %q", fee.GetLoanId())
	}

	resp, body = authedRequest(
		t, http.MethodGet, "/v1/late-fees",
		httpdelivery.RoleLibrarian, "librarian-1", "", nil,
	)
	expectStatus(t, resp, body, http.StatusOK)
	fees := &queries.LateFeeList{}
	if err := protojson.Unmarshal(body, fees); err != nil {
		t.Fatalf("decode late fee list: %v", err)
	}
	if len(fees.GetLateFees()) != 1 || fees.GetLateFees()[0].GetLoanId() != loanID {
		t.Fatalf("unexpected late fee list: %+v", fees.GetLateFees())
	}
}

func TestScenarioCheckoutConflictRejected(t *testing.T) {
	resetDB(t)
	flowKey := "checkout-conflict-rejected"
	copyID := "copy-conflict"
	loanID := "loan-conflict"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", flowKey, registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", flowKey,
		checkoutCopyBody(loanID, "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-2", flowKey,
		checkoutCopyBody("loan-second", "patron-2", "2026-01-10T11:00:00Z", "2026-01-12T11:00:00Z"),
	)
	expectStatus(t, resp, body, http.StatusConflict)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey,
		returnCopyBody("loan-unknown", "2026-01-11T10:00:00Z"),
	)
	expectStatus(t, resp, body, http.StatusConflict)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "checked_out" &&
			v.GetActiveLoanId() == loanID &&
			v.GetActivePatronId() == "patron-1" &&
			v.GetDueAt() == dueAtStr &&
			v.GetLastReturnedAt() == ""
	})
}
