//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
	deliveryhttp "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

func singleReservationEntry(
	t *testing.T,
	view *queriesv1.ReservationQueueView,
	reservationID string,
) *queriesv1.ReservationQueueEntry {
	t.Helper()
	var found *queriesv1.ReservationQueueEntry
	for _, entry := range view.GetEntries() {
		if entry.GetReservationId() == reservationID {
			found = entry
		}
	}
	if found == nil {
		t.Fatalf("reservation %s not found in queue view %+v", reservationID, view)
	}
	return found
}

func TestReserveAndCancelCopy(t *testing.T) {
	resetState(t)
	const flowKey = "reserve-and-cancel-copy"

	copyID := uuid.NewString()
	reservationID := uuid.NewString()
	patronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Reserve And Cancel Copy")

	placedAt := baseClockTime
	res := reserveCopy(t, copyID, reservationID, patronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("reserve status %d body %s", res.status, res.body)
	}
	responseMap := decodeBodyMap(t, res.body)
	if responseMap["reservation_id"] != reservationID {
		t.Fatalf("reserve response reservation_id = %v, want %s", responseMap["reservation_id"], reservationID)
	}

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	view, viewRes := fetchReservationQueue(t, copyID, patronToken)
	if viewRes.status != http.StatusOK {
		t.Fatalf("get reservation queue status %d body %s", viewRes.status, viewRes.body)
	}
	if view.GetCopyId() != copyID || len(view.GetEntries()) != 1 {
		t.Fatalf("unexpected queue after reserve: %+v", view)
	}
	entry := singleReservationEntry(t, view, reservationID)
	if entry.GetCopyId() != copyID ||
		entry.GetPatronId() != patronID ||
		entry.GetStatus() != "queued" ||
		entry.GetPosition() != 1 ||
		entry.GetPlacedAt() != formatTime(placedAt) ||
		entry.GetLoanId() != "" ||
		entry.GetReadyAt() != "" ||
		entry.GetClaimedAt() != "" ||
		entry.GetCancelledAt() != "" {
		t.Fatalf("unexpected queued reservation entry: %+v", entry)
	}

	cancelTime := placedAt.Add(5 * time.Minute)
	fx.clock.Set(cancelTime)
	res = cancelReservation(t, copyID, reservationID, patronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("cancel status %d body %s", res.status, res.body)
	}
	view, viewRes = fetchReservationQueue(t, copyID, patronToken)
	if viewRes.status != http.StatusOK {
		t.Fatalf("get reservation queue after cancel status %d body %s", viewRes.status, viewRes.body)
	}
	entry = singleReservationEntry(t, view, reservationID)
	if entry.GetStatus() != "cancelled" ||
		entry.GetCancelledAt() != formatTime(cancelTime) ||
		entry.GetPlacedAt() != formatTime(placedAt) ||
		entry.GetReadyAt() != "" ||
		entry.GetClaimedAt() != "" ||
		entry.GetLoanId() != "" {
		t.Fatalf("unexpected cancelled reservation entry: %+v", entry)
	}
	if got := rawTraceCount(flowKey, "projection", "reservation_queue"); got != 2 {
		t.Fatalf("expected 2 inline reservation_queue projections for flow %s, got %d", flowKey, got)
	}
}

func TestReserveCopyDuplicateNoop(t *testing.T) {
	resetState(t)
	const flowKey = "reserve-copy-duplicate-noop"

	copyID := uuid.NewString()
	reservationID := uuid.NewString()
	patronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Reserve Duplicate Noop Copy")
	mustReserveCopy(t, copyID, reservationID, patronID)

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	before, beforeRes := fetchReservationQueue(t, copyID, patronToken)
	if beforeRes.status != http.StatusOK {
		t.Fatalf("get reservation queue before noop status %d body %s", beforeRes.status, beforeRes.body)
	}

	fx.clock.Set(baseClockTime.Add(time.Hour))
	res := reserveCopy(t, copyID, reservationID, patronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("duplicate reserve status %d body %s", res.status, res.body)
	}

	after, afterRes := fetchReservationQueue(t, copyID, patronToken)
	if afterRes.status != http.StatusOK {
		t.Fatalf("get reservation queue after noop status %d body %s", afterRes.status, afterRes.body)
	}
	if len(before.GetEntries()) != 1 || len(after.GetEntries()) != 1 {
		t.Fatalf("duplicate reserve changed queue length: before=%+v after=%+v", before, after)
	}
	beforeEntry := before.GetEntries()[0]
	afterEntry := after.GetEntries()[0]
	if afterEntry.GetReservationId() != beforeEntry.GetReservationId() ||
		afterEntry.GetStatus() != beforeEntry.GetStatus() ||
		afterEntry.GetPosition() != beforeEntry.GetPosition() ||
		afterEntry.GetPlacedAt() != beforeEntry.GetPlacedAt() {
		t.Fatalf("duplicate reserve mutated queue: before=%+v after=%+v", beforeEntry, afterEntry)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationPlaced"); got != 0 {
		t.Fatalf("duplicate reserve emitted %d ReservationPlaced events, want 0", got)
	}
	if got := rawTraceCount(flowKey, "projection", "reservation_queue"); got != 0 {
		t.Fatalf("duplicate reserve emitted %d reservation_queue projections, want 0", got)
	}
}

func TestReserveCopyConflictRejected(t *testing.T) {
	resetState(t)
	const flowKey = "reserve-copy-conflict-rejected"

	copyID := uuid.NewString()
	reservationID := uuid.NewString()
	firstPatronID := uuid.NewString()
	secondPatronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Reserve Conflict Copy")
	mustReserveCopy(t, copyID, reservationID, firstPatronID)

	res := reserveCopy(t, copyID, reservationID, secondPatronID, flowKey)
	if res.status != http.StatusConflict {
		t.Fatalf("expected 409 for reservation conflict, got %d body %s", res.status, res.body)
	}
	if !strings.Contains(string(res.body), "reservation conflict") {
		t.Fatalf("expected reservation conflict error, got %s", res.body)
	}

	view, viewRes := fetchReservationQueue(t, copyID, tokenFor(t, firstPatronID, deliveryhttp.RolePatron))
	if viewRes.status != http.StatusOK {
		t.Fatalf("get reservation queue status %d body %s", viewRes.status, viewRes.body)
	}
	entry := singleReservationEntry(t, view, reservationID)
	if entry.GetPatronId() != firstPatronID || entry.GetStatus() != "queued" || entry.GetPosition() != 1 {
		t.Fatalf("rejected conflict mutated reservation: %+v", entry)
	}

	// A different reservation id for a patron who already holds an active reservation is also rejected.
	duplicatePatron := reserveCopy(t, copyID, uuid.NewString(), firstPatronID, "")
	if duplicatePatron.status != http.StatusConflict {
		t.Fatalf("expected 409 for patron already reserved, got %d body %s", duplicatePatron.status, duplicatePatron.body)
	}
	if !strings.Contains(string(duplicatePatron.body), "patron already reserved copy") {
		t.Fatalf("expected patron already reserved error, got %s", duplicatePatron.body)
	}
}

func TestReturnNotifiesAndClaimsReservation(t *testing.T) {
	resetState(t)
	const flowKey = "return-notifies-and-claims-reservation"

	copyID := uuid.NewString()
	holderPatronID := uuid.NewString()
	holderLoanID := uuid.NewString()
	reservingPatronID := uuid.NewString()
	reservationID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Reservation Claim Copy")
	mustCheckoutCopy(t, copyID, holderLoanID, holderPatronID, 3)

	placedAt := baseClockTime
	res := reserveCopy(t, copyID, reservationID, reservingPatronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("reserve status %d body %s", res.status, res.body)
	}
	reservingToken := tokenFor(t, reservingPatronID, deliveryhttp.RolePatron)
	view, viewRes := fetchReservationQueue(t, copyID, reservingToken)
	if viewRes.status != http.StatusOK {
		t.Fatalf("get reservation queue status %d body %s", viewRes.status, viewRes.body)
	}
	entry := singleReservationEntry(t, view, reservationID)
	if entry.GetStatus() != "queued" || entry.GetPosition() != 1 || entry.GetPlacedAt() != formatTime(placedAt) {
		t.Fatalf("unexpected queued reservation: %+v", entry)
	}

	returnTime := baseClockTime.Add(3 * 24 * time.Hour)
	fx.clock.Set(returnTime)
	reservingToken = tokenFor(t, reservingPatronID, deliveryhttp.RolePatron)
	res = returnCopy(t, copyID, holderLoanID, holderPatronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("return status %d body %s", res.status, res.body)
	}
	start := time.Now()
	fx.tracker.WaitFor(t, loanReturnedHandlerName, flowKey, 1)
	entry = waitForReservationStatus(t, copyID, reservingToken, reservationID, "ready")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("reservation policy handler exceeded 2s freshness SLA: %v", elapsed)
	}
	if entry.GetCopyId() != copyID ||
		entry.GetPatronId() != reservingPatronID ||
		entry.GetStatus() != "ready" ||
		entry.GetPosition() != 1 ||
		entry.GetPlacedAt() != formatTime(placedAt) ||
		entry.GetReadyAt() != formatTime(returnTime) ||
		entry.GetLoanId() != "" ||
		entry.GetClaimedAt() != "" ||
		entry.GetCancelledAt() != "" {
		t.Fatalf("unexpected ready reservation entry: %+v", entry)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationReady"); got != 1 {
		t.Fatalf("expected 1 ReservationReady trace event for flow %s, got %d", flowKey, got)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationQueueEmpty"); got != 0 {
		t.Fatalf("expected 0 ReservationQueueEmpty trace events for flow %s, got %d", flowKey, got)
	}
	if got := rawTraceCount(flowKey, "policy", "ReservationPolicy"); got != 1 {
		t.Fatalf("expected 1 ReservationPolicy trace node for flow %s, got %d", flowKey, got)
	}

	claimingLoanID := uuid.NewString()
	checkoutTime := returnTime.Add(time.Hour)
	fx.clock.Set(checkoutTime)
	reservingToken = tokenFor(t, reservingPatronID, deliveryhttp.RolePatron)
	res = checkoutCopyWithReservation(t, copyID, claimingLoanID, reservingPatronID, reservationID, 7, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("reservation checkout status %d body %s", res.status, res.body)
	}
	start = time.Now()
	fx.tracker.WaitFor(t, reservationClaimRequestedHandlerName, flowKey, 1)
	entry = waitForReservationStatus(t, copyID, reservingToken, reservationID, "claimed")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("reservation claim policy handler exceeded 2s freshness SLA: %v", elapsed)
	}
	if entry.GetCopyId() != copyID ||
		entry.GetPatronId() != reservingPatronID ||
		entry.GetStatus() != "claimed" ||
		entry.GetLoanId() != claimingLoanID ||
		entry.GetPlacedAt() != formatTime(placedAt) ||
		entry.GetReadyAt() != formatTime(returnTime) ||
		entry.GetClaimedAt() != formatTime(checkoutTime) ||
		entry.GetCancelledAt() != "" {
		t.Fatalf("unexpected claimed reservation entry: %+v", entry)
	}
	if got := rawTraceCount(flowKey, "event", "CopyCheckedOut"); got != 1 {
		t.Fatalf("expected 1 CopyCheckedOut trace event for flow %s, got %d", flowKey, got)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationClaimRequested"); got != 1 {
		t.Fatalf("expected 1 ReservationClaimRequested trace event for flow %s, got %d", flowKey, got)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationClaimed"); got != 1 {
		t.Fatalf("expected 1 ReservationClaimed trace event for flow %s, got %d", flowKey, got)
	}
	if got := rawTraceCount(flowKey, "policy", "ReservationClaimPolicy"); got != 1 {
		t.Fatalf("expected 1 ReservationClaimPolicy trace node for flow %s, got %d", flowKey, got)
	}

	copyEntry, copyRes := fetchCopy(t, copyID, tokenFor(t, reservingPatronID, deliveryhttp.RolePatron))
	if copyRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", copyRes.status, copyRes.body)
	}
	wantDue := formatTime(checkoutTime.Add(7 * 24 * time.Hour))
	if copyEntry.GetStatus() != "checked_out" ||
		copyEntry.GetCurrentLoanId() != claimingLoanID ||
		copyEntry.GetCurrentPatronId() != reservingPatronID ||
		copyEntry.GetCheckedOutAt() != formatTime(checkoutTime) ||
		copyEntry.GetDueAt() != wantDue {
		t.Fatalf("unexpected claimed copy: %+v", copyEntry)
	}
}

func TestCheckoutBlockedByReadyReservationRejected(t *testing.T) {
	resetState(t)
	const flowKey = "checkout-blocked-by-ready-reservation-rejected"

	copyID := uuid.NewString()
	holderPatronID := uuid.NewString()
	holderLoanID := uuid.NewString()
	reservingPatronID := uuid.NewString()
	reservationID := uuid.NewString()
	blockedPatronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Blocked Checkout Copy")
	mustCheckoutCopy(t, copyID, holderLoanID, holderPatronID, 3)
	mustReserveCopy(t, copyID, reservationID, reservingPatronID)

	returnTime := baseClockTime.Add(3 * 24 * time.Hour)
	fx.clock.Set(returnTime)
	before := fx.tracker.Count(loanReturnedHandlerName, untracedTrackerKey)
	res := returnCopy(t, copyID, holderLoanID, holderPatronID, "")
	if res.status != http.StatusOK {
		t.Fatalf("setup return status %d body %s", res.status, res.body)
	}
	fx.tracker.WaitFor(t, loanReturnedHandlerName, untracedTrackerKey, before+1)
	waitForReservationStatus(t, copyID, tokenFor(t, reservingPatronID, deliveryhttp.RolePatron), reservationID, "ready")

	fx.clock.Set(returnTime.Add(5 * time.Minute))
	res = checkoutCopy(t, copyID, uuid.NewString(), blockedPatronID, 7, flowKey)
	if res.status != http.StatusConflict {
		t.Fatalf("expected 409 for blocked checkout, got %d body %s", res.status, res.body)
	}
	if !strings.Contains(string(res.body), "copy reserved for another patron") {
		t.Fatalf("expected copy reserved for another patron error, got %s", res.body)
	}
	if got := rawTraceCount(flowKey, "command", "CheckoutCopy"); got != 1 {
		t.Fatalf("expected 1 rejected CheckoutCopy trace node, got %d", got)
	}
	if got := rawTraceCount(flowKey, "event", "CopyCheckedOut"); got != 0 {
		t.Fatalf("blocked checkout must not emit CopyCheckedOut, got %d", got)
	}

	view, viewRes := fetchReservationQueue(t, copyID, tokenFor(t, reservingPatronID, deliveryhttp.RolePatron))
	if viewRes.status != http.StatusOK {
		t.Fatalf("get reservation queue status %d body %s", viewRes.status, viewRes.body)
	}
	entry := singleReservationEntry(t, view, reservationID)
	if entry.GetStatus() != "ready" || entry.GetPatronId() != reservingPatronID {
		t.Fatalf("blocked checkout mutated reservation: %+v", entry)
	}
	copyEntry, copyRes := fetchCopy(t, copyID, tokenFor(t, blockedPatronID, deliveryhttp.RolePatron))
	if copyRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", copyRes.status, copyRes.body)
	}
	if copyEntry.GetStatus() != "available" || copyEntry.GetCurrentLoanId() != "" {
		t.Fatalf("blocked checkout mutated copy: %+v", copyEntry)
	}
}

func TestReservationErrorMappingAndAuth(t *testing.T) {
	resetState(t)

	copyID := uuid.NewString()
	firstPatronID := uuid.NewString()
	secondPatronID := uuid.NewString()
	reservationID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Reservation Errors Copy")

	librarianToken := tokenFor(t, uuid.NewString(), deliveryhttp.RoleLibrarian)
	firstToken := tokenFor(t, firstPatronID, deliveryhttp.RolePatron)
	secondToken := tokenFor(t, secondPatronID, deliveryhttp.RolePatron)

	librarianReserve := doJSON(
		t,
		http.MethodPost,
		"/v1/copies/"+copyID+"/reservations",
		librarianToken,
		reserveCopyBody{ReservationID: reservationID, PatronID: firstPatronID},
		"",
	)
	if librarianReserve.status != http.StatusForbidden {
		t.Fatalf("expected 403 for librarian reserve, got %d body %s", librarianReserve.status, librarianReserve.body)
	}

	invalidReservation := doJSON(
		t,
		http.MethodPost,
		"/v1/copies/"+copyID+"/reservations",
		firstToken,
		reserveCopyBody{ReservationID: "not-a-uuid", PatronID: firstPatronID},
		"",
	)
	if invalidReservation.status != http.StatusBadRequest ||
		!strings.Contains(string(invalidReservation.body), "invalid reservation identifier") {
		t.Fatalf("expected 400 invalid reservation id, got %d body %s", invalidReservation.status, invalidReservation.body)
	}

	mustReserveCopy(t, copyID, reservationID, firstPatronID)

	missing := cancelReservation(t, copyID, uuid.NewString(), firstPatronID, "")
	if missing.status != http.StatusNotFound {
		t.Fatalf("expected 404 for missing reservation, got %d body %s", missing.status, missing.body)
	}
	wrongPatron := cancelReservation(t, copyID, reservationID, secondPatronID, "")
	if wrongPatron.status != http.StatusConflict ||
		!strings.Contains(string(wrongPatron.body), "wrong reservation patron") {
		t.Fatalf("expected 409 wrong reservation patron, got %d body %s", wrongPatron.status, wrongPatron.body)
	}

	// DELETE without a body falls back to the authenticated patron subject.
	cancelNoBody := doJSON(
		t,
		http.MethodDelete,
		"/v1/copies/"+copyID+"/reservations/"+reservationID,
		firstToken,
		nil,
		"",
	)
	if cancelNoBody.status != http.StatusOK {
		t.Fatalf("cancel without body status %d body %s", cancelNoBody.status, cancelNoBody.body)
	}
	repeatCancel := cancelReservation(t, copyID, reservationID, firstPatronID, "")
	if repeatCancel.status != http.StatusOK {
		t.Fatalf("repeat cancel status %d body %s", repeatCancel.status, repeatCancel.body)
	}
	resubmitCancelled := reserveCopy(t, copyID, reservationID, firstPatronID, "")
	if resubmitCancelled.status != http.StatusConflict ||
		!strings.Contains(string(resubmitCancelled.body), "reservation conflict") {
		t.Fatalf("expected 409 resubmitted cancelled reservation, got %d body %s", resubmitCancelled.status, resubmitCancelled.body)
	}

	secondReservationID := uuid.NewString()
	mustReserveCopy(t, copyID, secondReservationID, firstPatronID)
	invalidCancelID := cancelReservation(t, copyID, "not-a-uuid", firstPatronID, "")
	if invalidCancelID.status != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid cancel reservation id, got %d body %s", invalidCancelID.status, invalidCancelID.body)
	}
	invalidCheckoutReservation := doJSON(
		t,
		http.MethodPost,
		"/v1/copies/"+copyID+"/checkout",
		firstToken,
		checkoutCopyBody{
			LoanID:        uuid.NewString(),
			PatronID:      firstPatronID,
			ReservationID: "not-a-uuid",
			LoanDays:      7,
		},
		"",
	)
	if invalidCheckoutReservation.status != http.StatusBadRequest {
		t.Fatalf(
			"expected 400 invalid checkout reservation id, got %d body %s",
			invalidCheckoutReservation.status, invalidCheckoutReservation.body,
		)
	}

	// Both librarians and patrons can read the reservation queue view.
	view, viewRes := fetchReservationQueue(t, copyID, secondToken)
	if viewRes.status != http.StatusOK {
		t.Fatalf("patron get reservation queue status %d body %s", viewRes.status, viewRes.body)
	}
	if len(view.GetEntries()) != 2 {
		t.Fatalf("expected 2 queue entries (cancelled + queued), got %+v", view.GetEntries())
	}
	_, librarianView := fetchReservationQueue(t, copyID, librarianToken)
	if librarianView.status != http.StatusOK {
		t.Fatalf("librarian get reservation queue status %d body %s", librarianView.status, librarianView.body)
	}
	invalidQueueCopy := doJSON(t, http.MethodGet, "/v1/copies/not-a-uuid/reservations", librarianToken, nil, "")
	if invalidQueueCopy.status != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid queue copy id, got %d body %s", invalidQueueCopy.status, invalidQueueCopy.body)
	}
	emptyQueue, emptyRes := fetchReservationQueue(t, uuid.NewString(), librarianToken)
	if emptyRes.status != http.StatusOK || len(emptyQueue.GetEntries()) != 0 {
		t.Fatalf("expected empty queue for unknown copy, got %d body %s", emptyRes.status, emptyRes.body)
	}
}
