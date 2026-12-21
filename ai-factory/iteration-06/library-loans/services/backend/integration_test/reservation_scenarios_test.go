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

func reserveCopyBody(reservationID, patronID, reservedAt string) map[string]any {
	return map[string]any{
		"reservation_id": reservationID,
		"patron_id":      patronID,
		"reserved_at":    reservedAt,
	}
}

func cancelReservationBody(patronID, cancelledAt string) map[string]any {
	return map[string]any{
		"patron_id":    patronID,
		"cancelled_at": cancelledAt,
	}
}

func awaitReservation(
	t *testing.T,
	reservationID string,
	predicate func(*queries.ReservationView) bool,
) *queries.ReservationView {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var lastView *queries.ReservationView
	var lastStatus int
	for {
		resp, body := authedRequest(
			t, http.MethodGet, "/v1/reservations/"+reservationID,
			httpdelivery.RoleLibrarian, "lib-1", "", nil,
		)
		lastStatus = resp.StatusCode
		switch resp.StatusCode {
		case http.StatusOK:
			view := &queries.ReservationView{}
			if err := protojson.Unmarshal(body, view); err != nil {
				t.Fatalf("decode reservation %s: %v (body: %s)", reservationID, err, string(body))
			}
			lastView = view
			if predicate(view) {
				return view
			}
		case http.StatusNotFound:
		default:
			t.Fatalf("unexpected reservation status %d: %s", resp.StatusCode, string(body))
		}
		if time.Now().After(deadline) {
			t.Fatalf("reservation %s did not converge (status=%d view=%+v)", reservationID, lastStatus, lastView)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func awaitReservationList(
	t *testing.T,
	predicate func(*queries.ReservationList) bool,
) *queries.ReservationList {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var lastList *queries.ReservationList
	var lastStatus int
	for {
		resp, body := authedRequest(
			t, http.MethodGet, "/v1/reservations",
			httpdelivery.RoleLibrarian, "lib-1", "", nil,
		)
		lastStatus = resp.StatusCode
		if resp.StatusCode == http.StatusOK {
			list := &queries.ReservationList{}
			if err := protojson.Unmarshal(body, list); err != nil {
				t.Fatalf("decode reservation list: %v (body: %s)", err, string(body))
			}
			lastList = list
			if predicate(list) {
				return list
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("reservation list did not converge (status=%d list=%+v)", lastStatus, lastList)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestScenarioReservationQueueAndHandoff(t *testing.T) {
	resetDB(t)
	flowKey := "reservation-queue-and-handoff"
	copyID := "copy-handoff"
	reservationID := "res-handoff"
	firstReturnedAt := "2026-01-11T10:00:00Z"
	finalReturnedAt := "2026-01-12T11:00:00Z"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", flowKey, registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", flowKey,
		checkoutCopyBody("loan-handoff-1", "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-2", flowKey,
		reserveCopyBody(reservationID, "patron-2", "2026-01-10T10:30:00Z"),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	firstReturn := returnCopyBody("loan-handoff-1", firstReturnedAt)
	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey, firstReturn,
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey, firstReturn,
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-2", flowKey,
		checkoutCopyBody("loan-handoff-2", "patron-2", "2026-01-11T11:00:00Z", "2026-01-13T11:00:00Z"),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-2", flowKey,
		returnCopyBody("loan-handoff-2", finalReturnedAt),
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "available" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetDueAt() == "" &&
			v.GetLastReturnedAt() == finalReturnedAt
	})
	awaitReservation(t, reservationID, func(v *queries.ReservationView) bool {
		return v.GetStatus() == "ready" &&
			v.GetCopyId() == copyID &&
			v.GetPatronId() == "patron-2" &&
			v.GetQueuePosition() == 1 &&
			v.GetReservedAt() == "2026-01-10T10:30:00Z" &&
			v.GetReadyAt() == firstReturnedAt &&
			v.GetCancelledAt() == ""
	})
	awaitReservationList(t, func(list *queries.ReservationList) bool {
		return len(list.GetReservations()) == 1 &&
			list.GetReservations()[0].GetReservationId() == reservationID
	})
}

func TestScenarioReservationIdempotentCancel(t *testing.T) {
	resetDB(t)
	flowKey := "reservation-idempotent-cancel"
	copyID := "copy-cancel"
	reservationID := "res-cancel"
	reservedAt := "2026-01-10T10:30:00Z"
	cancelledAt := "2026-01-10T10:45:00Z"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", flowKey, registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	reserveBody := reserveCopyBody(reservationID, "patron-2", reservedAt)
	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-2", flowKey, reserveBody,
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-2", flowKey, reserveBody,
	)
	expectStatus(t, resp, body, http.StatusCreated)

	cancelBody := cancelReservationBody("patron-2", cancelledAt)
	resp, body = authedRequest(
		t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID,
		httpdelivery.RolePatron, "patron-2", flowKey, cancelBody,
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID,
		httpdelivery.RolePatron, "patron-2", flowKey, cancelBody,
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitReservation(t, reservationID, func(v *queries.ReservationView) bool {
		return v.GetStatus() == "cancelled" &&
			v.GetCopyId() == copyID &&
			v.GetPatronId() == "patron-2" &&
			v.GetQueuePosition() == 1 &&
			v.GetReservedAt() == reservedAt &&
			v.GetReadyAt() == "" &&
			v.GetCancelledAt() == cancelledAt
	})
	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "available" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetLastReturnedAt() == ""
	})
}

func TestScenarioOverdueReturnNotifiesReservation(t *testing.T) {
	resetDB(t)
	flowKey := "overdue-return-notifies-reservation"
	copyID := "copy-overdue-res"
	loanID := "loan-overdue-res"
	reservationID := "res-overdue"
	reservedAt := "2026-01-10T10:30:00Z"
	returnedAt := "2026-01-13T11:00:00Z"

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
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-2", flowKey,
		reserveCopyBody(reservationID, "patron-2", reservedAt),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", flowKey,
		returnCopyBody(loanID, returnedAt),
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "reserved" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetDueAt() == "" &&
			v.GetLastReturnedAt() == returnedAt
	})
	awaitLateFee(t, loanID, func(v *queries.LateFeeView) bool {
		return v.GetDaysOverdue() == 2 &&
			v.GetAmountCents() == 300 &&
			v.GetAssessedAt() == returnedAt
	})
	awaitReservation(t, reservationID, func(v *queries.ReservationView) bool {
		return v.GetStatus() == "ready" &&
			v.GetCopyId() == copyID &&
			v.GetPatronId() == "patron-2" &&
			v.GetQueuePosition() == 1 &&
			v.GetReservedAt() == reservedAt &&
			v.GetReadyAt() == returnedAt &&
			v.GetCancelledAt() == ""
	})
}
