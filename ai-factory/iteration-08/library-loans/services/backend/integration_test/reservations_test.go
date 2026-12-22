//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"
)

func TestReservationQueueAndClaimScenario(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	mustRegisterCopy(t, copyID, "isbn-res-claim", "Reservation Claim", 100, 5)

	checkoutAt := testBaseTime
	status, raw := doCheckoutCopy(t, patronAToken, flowReservationQueueAndClaim, copyID, checkoutCopyBody{
		CheckoutRef:  "co-res-claim-1",
		CheckedOutAt: &checkoutAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)
	checkedOut := decodeJSON[catalogEntryBody](t, raw)
	if checkedOut.Status != "checked_out" || checkedOut.BorrowerPatronID != patronAID {
		t.Fatalf("checkout response = %+v, want checked_out by %s", checkedOut, patronAID)
	}

	reservationID := newUUID()
	reservedAt := testBaseTime.Add(time.Hour)
	status, raw = doReserveCopy(t, patronBToken, flowReservationQueueAndClaim, copyID, reserveCopyBody{
		ReservationID: reservationID,
		ReservedAt:    &reservedAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/reservations", status, http.StatusCreated, raw)
	reserved := decodeJSON[reservationBody](t, raw)
	if reserved.ReservationID != reservationID || reserved.CopyID != copyID || reserved.PatronID != patronBID {
		t.Fatalf("reservation identifiers = %+v", reserved)
	}
	if reserved.Status != "queued" || reserved.QueuePosition != 1 {
		t.Fatalf("reservation status/position = %q/%d, want queued/1", reserved.Status, reserved.QueuePosition)
	}
	if !reserved.ReservedAt.Equal(reservedAt) || reserved.UpdatedAt.IsZero() {
		t.Fatalf("reservation timestamps = %v/%v, want reservedAt %v and non-zero updatedAt", reserved.ReservedAt, reserved.UpdatedAt, reservedAt)
	}

	returnAt := testBaseTime.Add(2 * 24 * time.Hour)
	status, raw = doReturnCopy(t, patronAToken, flowReservationQueueAndClaim, copyID, returnCopyBody{
		ReturnRef:  "ret-res-claim-1",
		ReturnedAt: &returnAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", status, http.StatusOK, raw)
	returned := decodeJSON[catalogEntryBody](t, raw)
	if returned.Status != "reserved" {
		t.Fatalf("returned copy status = %q, want reserved with queued reservation", returned.Status)
	}
	if returned.BorrowerPatronID != "" || returned.DueAt != nil {
		t.Fatalf("returned catalog entry should clear borrower/dueAt, got %+v", returned)
	}

	status, raw = doGetCatalogEntry(t, librarianToken, copyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+copyID, status, http.StatusOK, raw)
	catalogEntry := decodeJSON[catalogEntryBody](t, raw)
	if catalogEntry.Status != "reserved" {
		t.Fatalf("catalog status after return with reservation = %q, want reserved", catalogEntry.Status)
	}

	reservations := listReservationsForTest(t, librarianToken, copyID)
	if len(reservations) != 1 || reservations[0].Status != "ready" {
		t.Fatalf("reservations after return = %+v, want single ready reservation", reservations)
	}

	claimAt := returnAt.Add(time.Hour)
	status, raw = doCheckoutCopy(t, patronBToken, flowReservationQueueAndClaim, copyID, checkoutCopyBody{
		CheckoutRef:  "co-res-claim-2",
		CheckedOutAt: &claimAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)
	claimedEntry := decodeJSON[catalogEntryBody](t, raw)
	wantDue := claimAt.Add(5 * 24 * time.Hour)
	if claimedEntry.Status != "checked_out" || claimedEntry.BorrowerPatronID != patronBID {
		t.Fatalf("claimed catalog entry = %+v, want checked_out by %s", claimedEntry, patronBID)
	}
	if claimedEntry.DueAt == nil || !claimedEntry.DueAt.Equal(wantDue) {
		t.Fatalf("claimed dueAt = %v, want %v", claimedEntry.DueAt, wantDue)
	}

	reservations = listReservationsForTest(t, librarianToken, copyID)
	if len(reservations) != 1 || reservations[0].Status != "claimed" {
		t.Fatalf("reservations after claim = %+v, want single claimed reservation", reservations)
	}
}

func TestCancelReservationScenario(t *testing.T) {
	resetDB(t)

	copyID := newUUID()
	mustRegisterCopy(t, copyID, "isbn-res-cancel", "Reservation Cancel", 100, 5)

	checkoutAt := testBaseTime
	status, raw := doCheckoutCopy(t, patronAToken, flowCancelReservation, copyID, checkoutCopyBody{
		CheckoutRef:  "co-res-cancel-1",
		CheckedOutAt: &checkoutAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)

	reservationID := newUUID()
	reservedAt := testBaseTime.Add(time.Hour)
	status, raw = doReserveCopy(t, patronBToken, flowCancelReservation, copyID, reserveCopyBody{
		ReservationID: reservationID,
		ReservedAt:    &reservedAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/reservations", status, http.StatusCreated, raw)
	reserved := decodeJSON[reservationBody](t, raw)
	if reserved.Status != "queued" {
		t.Fatalf("reservation setup status = %q, want queued", reserved.Status)
	}

	status, raw = doCancelReservation(t, patronBToken, flowCancelReservation, copyID, reservationID)
	expectStatus(t, http.MethodDelete, "/v1/copies/"+copyID+"/reservations/"+reservationID, status, http.StatusOK, raw)
	cancelled := decodeJSON[reservationBody](t, raw)
	if cancelled.ReservationID != reservationID || cancelled.Status != "cancelled" {
		t.Fatalf("cancelled reservation = %+v, want cancelled reservation %s", cancelled, reservationID)
	}
	if cancelled.PatronID != patronBID {
		t.Fatalf("cancelled reservation patron = %q, want %q", cancelled.PatronID, patronBID)
	}

	reservations := listReservationsForTest(t, patronBToken, copyID)
	if len(reservations) != 1 || reservations[0].Status != "cancelled" {
		t.Fatalf("reservations after cancel = %+v, want single cancelled reservation", reservations)
	}

	status, raw = doGetCatalogEntry(t, librarianToken, copyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+copyID, status, http.StatusOK, raw)
	entry := decodeJSON[catalogEntryBody](t, raw)
	if entry.Status != "checked_out" || entry.BorrowerPatronID != patronAID {
		t.Fatalf("catalog after queued cancellation = %+v, want still checked_out by %s", entry, patronAID)
	}
}

func TestReturnLateWithReservationScenario(t *testing.T) {
	resetDB(t)

	// Untraced prior late return establishes an existing summary for patron A.
	priorCopyID := newUUID()
	mustRegisterCopy(t, priorCopyID, "isbn-prior-late", "Prior Late Return", 60, 1)
	mustCheckoutCopy(t, priorCopyID, patronAToken, "co-prior-late", testBaseTime)
	priorReturnAt := testBaseTime.Add(25 * time.Hour)
	mustReturnCopy(t, priorCopyID, patronAToken, "ret-prior-late", priorReturnAt)
	priorFees := waitForLateFees(t, 1)
	if len(priorFees) != 1 || priorFees[0].AmountCents != 60 {
		t.Fatalf("prior late fee = %+v, want single 60-cent fee", priorFees)
	}

	copyID := newUUID()
	mustRegisterCopy(t, copyID, "isbn-res-late", "Reservation Late Return", 140, 2)

	checkoutAt := testBaseTime
	status, raw := doCheckoutCopy(t, patronAToken, flowReturnLateWithReservation, copyID, checkoutCopyBody{
		CheckoutRef:  "co-res-late-1",
		CheckedOutAt: &checkoutAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/checkouts", status, http.StatusOK, raw)

	reservationID := newUUID()
	reservedAt := testBaseTime.Add(time.Hour)
	status, raw = doReserveCopy(t, patronBToken, flowReturnLateWithReservation, copyID, reserveCopyBody{
		ReservationID: reservationID,
		ReservedAt:    &reservedAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/reservations", status, http.StatusCreated, raw)

	dueAt := testBaseTime.Add(2 * 24 * time.Hour)
	returnAt := dueAt.Add(time.Hour)
	status, raw = doReturnCopy(t, patronAToken, flowReturnLateWithReservation, copyID, returnCopyBody{
		ReturnRef:  "ret-res-late-1",
		ReturnedAt: &returnAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+copyID+"/returns", status, http.StatusOK, raw)
	returned := decodeJSON[catalogEntryBody](t, raw)
	if returned.Status != "reserved" {
		t.Fatalf("late return with reservation status = %q, want reserved", returned.Status)
	}

	reservations := listReservationsForTest(t, librarianToken, copyID)
	if len(reservations) != 1 || reservations[0].Status != "ready" {
		t.Fatalf("reservations after late return = %+v, want single ready reservation", reservations)
	}

	fees := waitForLateFees(t, 2)
	var wantCount, wantTotal int64
	var wantLastAssessed time.Time
	for _, fee := range fees {
		wantCount++
		wantTotal += fee.AmountCents
		if fee.AssessedAt.After(wantLastAssessed) {
			wantLastAssessed = fee.AssessedAt
		}
	}
	if wantCount != 2 || wantTotal != 200 {
		t.Fatalf("late fee aggregate = count %d total %d, want count 2 total 200", wantCount, wantTotal)
	}

	summary := waitForPatronLateFeeSummary(t, patronAToken, patronAID, 2)
	if summary.PatronID != patronAID {
		t.Fatalf("summary patron_id = %q, want %q", summary.PatronID, patronAID)
	}
	if summary.FeeCount != wantCount || summary.TotalAmountCents != wantTotal {
		t.Fatalf("summary counts = %d/%d, want %d/%d", summary.FeeCount, summary.TotalAmountCents, wantCount, wantTotal)
	}
	if summary.LastAssessedAt == nil || summary.LastAssessedAt.IsZero() {
		t.Fatalf("summary lastAssessedAt is missing")
	}
	if !summary.LastAssessedAt.Equal(wantLastAssessed) {
		t.Fatalf("summary lastAssessedAt = %v, want %v", summary.LastAssessedAt, wantLastAssessed)
	}

	status, raw = doGetPatronLateFeeSummary(t, librarianToken, patronBID)
	expectStatus(t, http.MethodGet, "/v1/patrons/"+patronBID+"/late-fee-summary", status, http.StatusOK, raw)
	zeroSummary := decodeJSON[patronLateFeeSummaryBody](t, raw)
	if zeroSummary.PatronID != patronBID || zeroSummary.FeeCount != 0 || zeroSummary.TotalAmountCents != 0 {
		t.Fatalf("zero summary = %+v, want patron %s with zero counts", zeroSummary, patronBID)
	}
	if zeroSummary.LastAssessedAt != nil {
		t.Fatalf("zero summary lastAssessedAt = %v, want omitted", zeroSummary.LastAssessedAt)
	}
}

func TestReservationNoopsAndRejectionsScenario(t *testing.T) {
	resetDB(t)

	// Duplicate ReserveCopy no-op.
	noopReserveCopyID := newUUID()
	mustRegisterCopy(t, noopReserveCopyID, "isbn-res-noop", "Reservation Noop", 100, 5)
	mustCheckoutCopy(t, noopReserveCopyID, patronAToken, "co-res-noop", testBaseTime)
	noopReservationID := newUUID()
	mustReserveCopy(t, noopReserveCopyID, patronBToken, noopReservationID, testBaseTime.Add(time.Hour))
	versionBefore := copyVersion(t, noopReserveCopyID)
	duplicateReservedAt := testBaseTime.Add(2 * time.Hour)
	status, raw := doReserveCopy(t, patronBToken, flowReservationNoopsRejections, noopReserveCopyID, reserveCopyBody{
		ReservationID: noopReservationID,
		ReservedAt:    &duplicateReservedAt,
	})
	expectStatus(t, http.MethodPost, "/v1/copies/"+noopReserveCopyID+"/reservations", status, http.StatusCreated, raw)
	duplicateReserved := decodeJSON[reservationBody](t, raw)
	if duplicateReserved.Status != "queued" || duplicateReserved.QueuePosition != 1 {
		t.Fatalf("duplicate ReserveCopy response = %+v, want queued/1", duplicateReserved)
	}
	if versionAfter := copyVersion(t, noopReserveCopyID); versionAfter != versionBefore {
		t.Fatalf("noop ReserveCopy changed version from %d to %d", versionBefore, versionAfter)
	}

	// Duplicate CancelReservation no-op.
	noopCancelCopyID := newUUID()
	mustRegisterCopy(t, noopCancelCopyID, "isbn-cancel-noop", "Cancel Noop", 100, 5)
	mustCheckoutCopy(t, noopCancelCopyID, patronAToken, "co-cancel-noop", testBaseTime)
	noopCancelReservationID := newUUID()
	mustReserveCopy(t, noopCancelCopyID, patronBToken, noopCancelReservationID, testBaseTime.Add(time.Hour))
	mustCancelReservation(t, noopCancelCopyID, patronBToken, noopCancelReservationID)
	versionBeforeCancel := copyVersion(t, noopCancelCopyID)
	status, raw = doCancelReservation(t, patronBToken, flowReservationNoopsRejections, noopCancelCopyID, noopCancelReservationID)
	expectStatus(t, http.MethodDelete, "/v1/copies/"+noopCancelCopyID+"/reservations/"+noopCancelReservationID, status, http.StatusOK, raw)
	duplicateCancelled := decodeJSON[reservationBody](t, raw)
	if duplicateCancelled.Status != "cancelled" {
		t.Fatalf("duplicate CancelReservation response = %+v, want cancelled", duplicateCancelled)
	}
	if versionAfter := copyVersion(t, noopCancelCopyID); versionAfter != versionBeforeCancel {
		t.Fatalf("noop CancelReservation changed version from %d to %d", versionBeforeCancel, versionAfter)
	}

	// ReserveCopy on an available copy is rejected.
	availableCopyID := newUUID()
	mustRegisterCopy(t, availableCopyID, "isbn-res-available", "Available Copy", 100, 5)
	status, raw = doReserveCopy(t, patronBToken, flowReservationNoopsRejections, availableCopyID, reserveCopyBody{
		ReservationID: newUUID(),
		ReservedAt:    &duplicateReservedAt,
	})
	expectProblem(t, raw, http.StatusConflict, status, "copy_available_for_checkout")
	if version := copyVersion(t, availableCopyID); version != 1 {
		t.Fatalf("rejected ReserveCopy changed version to %d, want 1", version)
	}

	// CheckoutCopy on a reserved copy by the wrong patron is rejected.
	reservedCopyID := newUUID()
	mustRegisterCopy(t, reservedCopyID, "isbn-res-held", "Reserved Copy", 100, 5)
	mustCheckoutCopy(t, reservedCopyID, patronAToken, "co-res-held", testBaseTime)
	readyReservationID := newUUID()
	mustReserveCopy(t, reservedCopyID, patronBToken, readyReservationID, testBaseTime.Add(time.Hour))
	mustReturnCopy(t, reservedCopyID, patronAToken, "ret-res-held", testBaseTime.Add(2*24*time.Hour))
	versionBeforeReject := copyVersion(t, reservedCopyID)
	wrongCheckoutAt := testBaseTime.Add(2*24*time.Hour + time.Hour)
	status, raw = doCheckoutCopy(t, patronAToken, flowReservationNoopsRejections, reservedCopyID, checkoutCopyBody{
		CheckoutRef:  "co-res-wrong-patron",
		CheckedOutAt: &wrongCheckoutAt,
	})
	expectProblem(t, raw, http.StatusConflict, status, "copy_reserved_for_another_patron")
	if versionAfter := copyVersion(t, reservedCopyID); versionAfter != versionBeforeReject {
		t.Fatalf("rejected CheckoutCopy changed version from %d to %d", versionBeforeReject, versionAfter)
	}

	// Remaining reservation refusals.
	status, raw = doReserveCopy(t, patronBToken, "", newUUID(), reserveCopyBody{
		ReservationID: newUUID(),
		ReservedAt:    &duplicateReservedAt,
	})
	expectProblem(t, raw, http.StatusNotFound, status, "copy_not_found")

	status, raw = doCancelReservation(t, patronBToken, "", newUUID(), newUUID())
	expectProblem(t, raw, http.StatusNotFound, status, "copy_not_found")

	status, raw = doCancelReservation(t, patronBToken, "", noopReserveCopyID, newUUID())
	expectProblem(t, raw, http.StatusNotFound, status, "reservation_not_found")

	status, raw = doCancelReservation(t, patronAToken, "", noopReserveCopyID, noopReservationID)
	expectProblem(t, raw, http.StatusForbidden, status, "not_reservation_owner")

	status, raw = doReserveCopy(t, patronBToken, "", noopReserveCopyID, reserveCopyBody{
		ReservationID: newUUID(),
		ReservedAt:    &duplicateReservedAt,
	})
	expectProblem(t, raw, http.StatusConflict, status, "reservation_already_active")

	// Cancelling the ready reservation clears the hold and makes the copy available.
	status, raw = doCancelReservation(t, patronBToken, "", reservedCopyID, readyReservationID)
	expectStatus(t, http.MethodDelete, "/v1/copies/"+reservedCopyID+"/reservations/"+readyReservationID, status, http.StatusOK, raw)
	readyCancelled := decodeJSON[reservationBody](t, raw)
	if readyCancelled.Status != "cancelled" {
		t.Fatalf("ready cancellation status = %q, want cancelled", readyCancelled.Status)
	}
	status, raw = doGetCatalogEntry(t, librarianToken, reservedCopyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+reservedCopyID, status, http.StatusOK, raw)
	afterCancel := decodeJSON[catalogEntryBody](t, raw)
	if afterCancel.Status != "available" {
		t.Fatalf("catalog status after ready cancellation = %q, want available", afterCancel.Status)
	}
}

func listReservationsForTest(t *testing.T, token, copyID string) []reservationBody {
	t.Helper()
	status, raw := doListReservations(t, token, copyID)
	expectStatus(t, http.MethodGet, "/v1/copies/"+copyID+"/reservations", status, http.StatusOK, raw)
	return decodeJSON[listReservationsBody](t, raw).Reservations
}

func waitForPatronLateFeeSummary(
	t *testing.T,
	token string,
	patronID string,
	expectedCount int64,
) patronLateFeeSummaryBody {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last patronLateFeeSummaryBody
	for {
		status, raw := doGetPatronLateFeeSummary(t, token, patronID)
		if status == http.StatusOK {
			last = decodeJSON[patronLateFeeSummaryBody](t, raw)
			if last.FeeCount >= expectedCount {
				return last
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for patron %s summary count %d, last=%+v status=%d body=%s", patronID, expectedCount, last, status, string(raw))
		}
		time.Sleep(25 * time.Millisecond)
	}
}
