//go:build integration

package integrationtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/projections"
	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
	httpdelivery "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

func TestReserveCopyRejectsPatronHoldingActiveLoan(t *testing.T) {
	resetDB(t)
	copyID := "copy-probe-loan"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", "",
		checkoutCopyBody("loan-probe", "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-1", "",
		reserveCopyBody("res-probe-loan", "patron-1", "2026-01-10T10:30:00Z"),
	)
	expectStatus(t, resp, body, http.StatusConflict)
	if !strings.Contains(string(body), "patron already holds loan") {
		t.Fatalf("expected patron already holds loan error, got %s", string(body))
	}
}

func TestCancelReservationRejectsNonOwner(t *testing.T) {
	resetDB(t)
	copyID := "copy-probe-own"
	reservationID := "res-probe-own"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-1", "",
		reserveCopyBody(reservationID, "patron-1", "2026-01-10T10:30:00Z"),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID,
		httpdelivery.RolePatron, "patron-2", "",
		cancelReservationBody("patron-2", "2026-01-10T10:45:00Z"),
	)
	expectStatus(t, resp, body, http.StatusForbidden)
	if !strings.Contains(string(body), "reservation not owned") {
		t.Fatalf("expected reservation not owned error, got %s", string(body))
	}

	awaitReservation(t, reservationID, func(v *queries.ReservationView) bool {
		return v.GetStatus() == "waiting" &&
			v.GetPatronId() == "patron-1" &&
			v.GetCancelledAt() == ""
	})
}

func TestCheckoutReservedCopyBlockedForOtherPatron(t *testing.T) {
	resetDB(t)
	copyID := "copy-probe-reserved"
	reservationID := "res-probe-reserved"
	reservedPatron := "patron-2"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", "",
		checkoutCopyBody("loan-probe-handoff", "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, reservedPatron, "",
		reserveCopyBody(reservationID, reservedPatron, "2026-01-10T10:30:00Z"),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", "",
		returnCopyBody("loan-probe-handoff", "2026-01-11T10:00:00Z"),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-3", "",
		checkoutCopyBody("loan-probe-blocked", "patron-3", "2026-01-11T11:00:00Z", "2026-01-13T11:00:00Z"),
	)
	expectStatus(t, resp, body, http.StatusConflict)
	if !strings.Contains(string(body), "copy reserved for another patron") {
		t.Fatalf("expected copy reserved for another patron error, got %s", string(body))
	}
}

func TestCancelReadyReservationReleasesCatalogStatus(t *testing.T) {
	resetDB(t)
	copyID := "copy-probe-ready"
	reservationID := "res-probe-ready"
	returnedAt := "2026-01-11T10:00:00Z"
	cancelledAt := "2026-01-11T10:15:00Z"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", "",
		checkoutCopyBody("loan-probe-ready", "patron-1", checkedOutAtStr, dueAtStr),
	)
	expectStatus(t, resp, body, http.StatusOK)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/reservations",
		httpdelivery.RolePatron, "patron-2", "",
		reserveCopyBody(reservationID, "patron-2", "2026-01-10T10:30:00Z"),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/return",
		httpdelivery.RolePatron, "patron-1", "",
		returnCopyBody("loan-probe-ready", returnedAt),
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "reserved" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetLastReturnedAt() == returnedAt
	})

	resp, body = authedRequest(
		t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID,
		httpdelivery.RolePatron, "patron-2", "",
		cancelReservationBody("patron-2", cancelledAt),
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "available" &&
			v.GetActiveLoanId() == "" &&
			v.GetActivePatronId() == "" &&
			v.GetDueAt() == "" &&
			v.GetLastReturnedAt() == returnedAt
	})
	awaitReservation(t, reservationID, func(v *queries.ReservationView) bool {
		return v.GetStatus() == "cancelled" &&
			v.GetReadyAt() == returnedAt &&
			v.GetCancelledAt() == cancelledAt
	})
}

func TestGetReservationNotFound(t *testing.T) {
	resetDB(t)

	resp, body := authedRequest(
		t, http.MethodGet, "/v1/reservations/res-missing",
		httpdelivery.RoleLibrarian, "librarian-1", "", nil,
	)
	expectStatus(t, resp, body, http.StatusNotFound)
	if !strings.Contains(string(body), "reservation not found") {
		t.Fatalf("expected reservation not found error, got %s", string(body))
	}
}

func TestParallelReserveCopySamePatronOCC(t *testing.T) {
	resetDB(t)
	copyID := "copy-probe-parallel"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	const workers = 2
	statuses := make([]int, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			statuses[idx] = postReservation(copyID, fmt.Sprintf("res-race-%d", idx), "patron-race")
		}(i)
	}
	close(start)
	wg.Wait()

	for idx, status := range statuses {
		if status != http.StatusCreated {
			t.Fatalf("reservation worker %d returned status %d", idx, status)
		}
	}

	list := awaitReservationList(t, func(l *queries.ReservationList) bool {
		if len(l.GetReservations()) != 1 {
			return false
		}
		view := l.GetReservations()[0]
		return view.GetCopyId() == copyID &&
			view.GetPatronId() == "patron-race" &&
			view.GetStatus() == "waiting" &&
			(view.GetReservationId() == "res-race-0" || view.GetReservationId() == "res-race-1")
	})
	if len(list.GetReservations()) != 1 {
		t.Fatalf("expected exactly one active reservation, got %+v", list.GetReservations())
	}
}

func TestCatalogProjectionHandlesCancelledBeforeReady(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	store := projections.NewCatalogViewsStore(env.app.Pool())

	t.Run("cancelled reservation blocks stale ready", func(t *testing.T) {
		copyID := "copy-order-cancelled-first"
		reservationID := "res-order-cancelled-first"
		if err := store.ApplyCopyRegistered(ctx, &publicevents.CopyRegistered{
			CopyId:       copyID,
			Title:        "Ordering Copy",
			Isbn:         "9780000000010",
			RegisteredAt: "2026-01-10T09:00:00Z",
		}, 1); err != nil {
			t.Fatalf("apply CopyRegistered: %v", err)
		}
		if err := store.ApplyReservationCancelled(ctx, &publicevents.ReservationCancelled{
			CopyId:        copyID,
			ReservationId: reservationID,
			PatronId:      "patron-2",
			CancelledAt:   "2026-01-11T10:15:00Z",
		}, 4); err != nil {
			t.Fatalf("apply ReservationCancelled: %v", err)
		}
		if err := store.ApplyReservationReady(ctx, &publicevents.ReservationReady{
			CopyId:        copyID,
			ReservationId: reservationID,
			PatronId:      "patron-2",
			ReadyAt:       "2026-01-11T10:00:00Z",
		}, 3); err != nil {
			t.Fatalf("apply ReservationReady: %v", err)
		}
		status, activeReservationID := readCatalogReservationState(t, copyID)
		if status != "available" || activeReservationID != "" {
			t.Fatalf("expected available without active reservation, got status=%q active_reservation_id=%q", status, activeReservationID)
		}
	})

	t.Run("different cancelled reservation does not block ready", func(t *testing.T) {
		copyID := "copy-order-other-cancelled"
		reservationID := "res-order-ready"
		if err := store.ApplyCopyRegistered(ctx, &publicevents.CopyRegistered{
			CopyId:       copyID,
			Title:        "Ordering Copy",
			Isbn:         "9780000000011",
			RegisteredAt: "2026-01-10T09:00:00Z",
		}, 1); err != nil {
			t.Fatalf("apply CopyRegistered: %v", err)
		}
		if err := store.ApplyReservationCancelled(ctx, &publicevents.ReservationCancelled{
			CopyId:        copyID,
			ReservationId: "res-order-other",
			PatronId:      "patron-3",
			CancelledAt:   "2026-01-11T10:15:00Z",
		}, 4); err != nil {
			t.Fatalf("apply ReservationCancelled: %v", err)
		}
		if err := store.ApplyReservationReady(ctx, &publicevents.ReservationReady{
			CopyId:        copyID,
			ReservationId: reservationID,
			PatronId:      "patron-2",
			ReadyAt:       "2026-01-11T10:00:00Z",
		}, 3); err != nil {
			t.Fatalf("apply ReservationReady: %v", err)
		}
		status, activeReservationID := readCatalogReservationState(t, copyID)
		if status != "reserved" || activeReservationID != reservationID {
			t.Fatalf("expected reserved for %q, got status=%q active_reservation_id=%q", reservationID, status, activeReservationID)
		}
	})
}

func readCatalogReservationState(t *testing.T, copyID string) (string, string) {
	t.Helper()
	var status, activeReservationID string
	err := env.app.Pool().QueryRow(
		context.Background(),
		`SELECT status, active_reservation_id FROM lending.catalog_views WHERE copy_id = $1`,
		copyID,
	).Scan(&status, &activeReservationID)
	if err != nil {
		t.Fatalf("read catalog_views reservation state for %s: %v", copyID, err)
	}
	return status, activeReservationID
}

func postReservation(copyID, reservationID, patronID string) int {
	raw, err := json.Marshal(reserveCopyBody(reservationID, patronID, "2026-01-10T10:30:00Z"))
	if err != nil {
		return 0
	}
	req, err := http.NewRequest(
		http.MethodPost,
		env.server.URL+"/v1/copies/"+copyID+"/reservations",
		strings.NewReader(string(raw)),
	)
	if err != nil {
		return 0
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testBearerToken)
	req.Header.Set(httpdelivery.HeaderActorRole, httpdelivery.RolePatron)
	req.Header.Set(httpdelivery.HeaderActorID, patronID)
	resp, err := env.httpClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}
