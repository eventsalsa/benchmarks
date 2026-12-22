//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

func TestRegisterCopyScenario(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	body := registerCopyBodyFor(copyID, "978-0134190440", "The Go Programming Language", 125, 14)
	status, raw := doRegisterCopy(t, librarianToken, flowRegisterCopy, body)
	expectStatus(t, http.MethodPost, "/v1/copies", status, http.StatusCreated, raw)

	entry := decodeJSON[catalogEntryBody](t, raw)
	if entry.CopyID != copyID || entry.ISBN != body.ISBN || entry.Title != body.Title {
		t.Fatalf("registered entry = %+v, want copy_id=%s isbn=%s title=%s", entry, copyID, body.ISBN, body.Title)
	}
	if entry.DailyLateFeeCents != 125 || entry.MaxLoanDays != 14 {
		t.Fatalf("registered entry fee/days = %d/%d, want 125/14", entry.DailyLateFeeCents, entry.MaxLoanDays)
	}
	if entry.Status != "available" {
		t.Fatalf("registered entry status = %q, want available", entry.Status)
	}
	if entry.BorrowerPatronID != "" || entry.DueAt != nil {
		t.Fatalf("registered entry should have no borrower or due date, got %+v", entry)
	}

	status, raw = doGetCatalogEntry(t, patronAToken, copyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+copyID, status, http.StatusOK, raw)
	got := decodeJSON[catalogEntryBody](t, raw)
	if got.CopyID != copyID || got.Status != "available" {
		t.Fatalf("get catalog entry = %+v, want available copy %s", got, copyID)
	}

	status, raw = doListCatalog(t, librarianToken)
	expectStatus(t, http.MethodGet, "/v1/copies", status, http.StatusOK, raw)
	catalog := decodeJSON[listCatalogBody](t, raw)
	if len(catalog.Entries) != 1 || catalog.Entries[0].CopyID != copyID {
		t.Fatalf("catalog entries = %+v, want single copy %s", catalog.Entries, copyID)
	}
}

func TestCatalogIdempotencyAndValidation(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	mustRegisterCopy(t, copyID, "isbn-1", "Domain-Driven Design", 100, 7)

	// Identical re-registration is a no-op.
	status, raw := doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(copyID, "isbn-1", "Domain-Driven Design", 100, 7))
	expectStatus(t, http.MethodPost, "/v1/copies", status, http.StatusCreated, raw)
	if version := copyVersion(t, copyID); version != 1 {
		t.Fatalf("identical re-registration changed version to %d, want 1", version)
	}

	// Conflicting re-registration is rejected.
	status, raw = doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(copyID, "isbn-2", "Conflicting Title", 100, 7))
	expectProblem(t, raw, http.StatusConflict, status, "copy_already_exists")

	status, raw = doListCatalog(t, patronAToken)
	expectStatus(t, http.MethodGet, "/v1/copies", status, http.StatusOK, raw)
	catalog := decodeJSON[listCatalogBody](t, raw)
	if len(catalog.Entries) != 1 {
		t.Fatalf("catalog count = %d, want 1", len(catalog.Entries))
	}

	// Unknown copy returns 404 Problem.
	status, raw = doGetCatalogEntry(t, patronAToken, newUUID())
	expectProblem(t, raw, http.StatusNotFound, status, "copy_not_found")

	// Invalid payloads return 400 before touching the domain.
	status, raw = doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(newUUID(), "", "Empty ISBN", 100, 7))
	expectProblem(t, raw, http.StatusBadRequest, status, "invalid_request")

	status, raw = doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(newUUID(), "isbn-3", "Negative Fee", -1, 7))
	expectProblem(t, raw, http.StatusBadRequest, status, "invalid_request")

	status, raw = doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(newUUID(), "isbn-4", "Whitespace ISBN", 0, 7))
	expectStatus(t, http.MethodPost, "/v1/copies", status, http.StatusCreated, raw)

	status, raw = doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(newUUID(), "   ", "Whitespace ISBN", 0, 7))
	expectProblem(t, raw, http.StatusBadRequest, status, "invalid_argument")

	status, raw = doRegisterCopy(t, librarianToken, "", registerCopyBodyFor(newUUID(), "isbn-5", "Zero Days", 0, 0))
	expectProblem(t, raw, http.StatusBadRequest, status, "invalid_request")
}
