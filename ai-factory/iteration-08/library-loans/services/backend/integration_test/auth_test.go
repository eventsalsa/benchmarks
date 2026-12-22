//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

func TestAuthProbes(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	registerBody := registerCopyBodyFor(copyID, "isbn-auth", "Auth Copy", 100, 7)

	status, raw := doRegisterCopy(t, "", "", registerBody)
	expectProblem(t, raw, http.StatusUnauthorized, status, "unauthorized")

	status, raw = doRegisterCopy(t, "not-a-real-token", "", registerBody)
	expectProblem(t, raw, http.StatusUnauthorized, status, "unauthorized")

	// Patron cannot register copies; the command bus must never run.
	status, raw = doRegisterCopy(t, patronAToken, "", registerBody)
	expectProblem(t, raw, http.StatusForbidden, status, "forbidden")
	status, raw = doGetCatalogEntry(t, librarianToken, copyID)
	expectProblem(t, raw, http.StatusNotFound, status, "copy_not_found")

	// Librarian cannot check out or return copies; authorization happens before dispatch.
	checkoutBody := checkoutCopyBody{CheckoutRef: "co-auth"}
	status, raw = doCheckoutCopy(t, librarianToken, "", copyID, checkoutBody)
	expectProblem(t, raw, http.StatusForbidden, status, "forbidden")
	returnBody := returnCopyBody{ReturnRef: "ret-auth"}
	status, raw = doReturnCopy(t, librarianToken, "", copyID, returnBody)
	expectProblem(t, raw, http.StatusForbidden, status, "forbidden")

	// Librarian cannot reserve or cancel reservations.
	reserveBody := reserveCopyBody{ReservationID: newUUID()}
	status, raw = doReserveCopy(t, librarianToken, "", copyID, reserveBody)
	expectProblem(t, raw, http.StatusForbidden, status, "forbidden")
	reservationID := newUUID()
	status, raw = doCancelReservation(t, librarianToken, "", copyID, reservationID)
	expectProblem(t, raw, http.StatusForbidden, status, "forbidden")

	// Missing credentials cannot read reservation or summary views.
	status, raw = requestAPI(t, http.MethodGet, "/v1/copies/"+copyID+"/reservations", "", "", nil)
	expectProblem(t, raw, http.StatusUnauthorized, status, "unauthorized")
	status, raw = requestAPI(t, http.MethodGet, "/v1/patrons/"+patronAID+"/late-fee-summary", "", "", nil)
	expectProblem(t, raw, http.StatusUnauthorized, status, "unauthorized")

	// Patrons may read catalog, reservation, and late fee views.
	status, raw = doListCatalog(t, patronAToken)
	expectStatus(t, http.MethodGet, "/v1/copies", status, http.StatusOK, raw)
	catalog := decodeJSON[listCatalogBody](t, raw)
	if len(catalog.Entries) != 0 {
		t.Fatalf("catalog after rejected requests has %d entries, want 0", len(catalog.Entries))
	}
	status, raw = doListLateFees(t, patronAToken)
	expectStatus(t, http.MethodGet, "/v1/late-fees", status, http.StatusOK, raw)
	status, raw = doListReservations(t, patronAToken, copyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+copyID+"/reservations", status, http.StatusOK, raw)
	status, raw = doGetPatronLateFeeSummary(t, patronAToken, patronAID)
	expectStatus(t, http.MethodGet, "/v1/patrons/"+patronAID+"/late-fee-summary", status, http.StatusOK, raw)
}
