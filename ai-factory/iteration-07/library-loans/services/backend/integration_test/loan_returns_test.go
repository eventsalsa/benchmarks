//go:build integration

package integration_test

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
	deliveryhttp "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

func setupCheckedOutCopy(t *testing.T, copyID, loanID, patronID string, loanDays int) {
	t.Helper()
	mustRegisterCopy(t, copyID, "9780131103627", "Copy "+copyID)
	mustCheckoutCopy(t, copyID, loanID, patronID, loanDays)
}

func assertReservationQueueEmpty(t *testing.T, copyID, token string) {
	t.Helper()
	view, res := fetchReservationQueue(t, copyID, token)
	if res.status != http.StatusOK {
		t.Fatalf("get reservation queue status %d body %s", res.status, res.body)
	}
	if view.GetCopyId() != copyID || len(view.GetEntries()) != 0 {
		t.Fatalf("expected empty reservation queue for copy %s, got %+v", copyID, view)
	}
}

func TestReturnOnTime(t *testing.T) {
	resetState(t)
	const flowKey = "return-on-time"

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	setupCheckedOutCopy(t, copyID, loanID, patronID, 3)

	returnTime := baseClockTime.Add(3 * 24 * time.Hour)
	fx.clock.Set(returnTime)

	res := returnCopy(t, copyID, loanID, patronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("return status %d body %s", res.status, res.body)
	}
	start := time.Now()
	fx.tracker.WaitFor(t, loanReturnedHandlerName, flowKey, 1)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("reservation policy handler exceeded 2s freshness SLA: %v", elapsed)
	}
	if got := fx.tracker.Count(lateReturnRecordedHandlerName, flowKey); got != 0 {
		t.Fatalf("on-time return must not invoke late return subscriber, got %d", got)
	}
	if got := fx.tracker.Count(patronLateFeesHandlerName, flowKey); got != 0 {
		t.Fatalf("on-time return must not invoke late fee projector, got %d", got)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationQueueEmpty"); got != 1 {
		t.Fatalf("expected 1 ReservationQueueEmpty trace event for flow %s, got %d", flowKey, got)
	}

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	assertReservationQueueEmpty(t, copyID, patronToken)

	entry, entryRes := fetchCopy(t, copyID, patronToken)
	if entryRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", entryRes.status, entryRes.body)
	}
	if entry.GetStatus() != "available" ||
		entry.GetCurrentLoanId() != "" ||
		entry.GetCurrentPatronId() != "" ||
		entry.GetDueAt() != "" ||
		entry.GetCheckedOutAt() != "" ||
		entry.GetLastLoanId() != loanID ||
		entry.GetLastBorrowerId() != patronID ||
		entry.GetReturnedAt() != formatTime(returnTime) {
		t.Fatalf("unexpected returned copy: %+v", entry)
	}

	summary, summaryRes := fetchPatronLateFees(t, patronID, patronToken)
	if summaryRes.status != http.StatusOK {
		t.Fatalf("get late fees status %d body %s", summaryRes.status, summaryRes.body)
	}
	if summary.GetPatronId() != patronID ||
		summary.GetTotalFeeCents() != 0 ||
		summary.GetAssessedLoans() != 0 ||
		len(summary.GetLoanIds()) != 0 ||
		summary.GetUpdatedAt() != "" ||
		summary.GetLastFeeCents() != 0 ||
		summary.GetLastLoanId() != "" ||
		summary.GetLastCopyId() != "" ||
		len(summary.GetEntries()) != 0 {
		t.Fatalf("unexpected on-time late fee summary: %+v", summary)
	}
	summaryMap := decodeBodyMap(t, summaryRes.body)
	for _, key := range []string{
		"patron_id", "total_fee_cents", "assessed_loans", "loan_ids", "updated_at",
		"last_fee_cents", "last_loan_id", "last_copy_id", "entries",
	} {
		if _, ok := summaryMap[key]; !ok {
			t.Fatalf("expected %q in protojson late fee body: %s", key, summaryRes.body)
		}
	}
}

func TestReturnLateAssessesFee(t *testing.T) {
	resetState(t)
	const flowKey = "return-late-assesses-fee"

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	setupCheckedOutCopy(t, copyID, loanID, patronID, 2)

	dueAt := baseClockTime.Add(2 * 24 * time.Hour)
	returnTime := dueAt.Add(49 * time.Hour)
	fx.clock.Set(returnTime)

	res := returnCopy(t, copyID, loanID, patronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("return status %d body %s", res.status, res.body)
	}
	start := time.Now()
	fx.tracker.WaitFor(t, loanReturnedHandlerName, flowKey, 1)
	fx.tracker.WaitFor(t, lateReturnRecordedHandlerName, flowKey, 1)
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, flowKey, 1)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("late return policy/projection handlers exceeded 2s freshness SLA: %v", elapsed)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationQueueEmpty"); got != 1 {
		t.Fatalf("expected 1 ReservationQueueEmpty trace event for flow %s, got %d", flowKey, got)
	}
	if got := rawTraceCount(flowKey, "event", "LateFeeAssessed"); got != 1 {
		t.Fatalf("expected 1 LateFeeAssessed trace event for flow %s, got %d", flowKey, got)
	}

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	assertReservationQueueEmpty(t, copyID, patronToken)
	summary, summaryRes := fetchPatronLateFees(t, patronID, patronToken)
	if summaryRes.status != http.StatusOK {
		t.Fatalf("get late fees status %d body %s", summaryRes.status, summaryRes.body)
	}
	if summary.GetPatronId() != patronID ||
		summary.GetTotalFeeCents() != 150 ||
		summary.GetAssessedLoans() != 1 ||
		len(summary.GetLoanIds()) != 1 ||
		summary.GetLoanIds()[0] != loanID ||
		summary.GetUpdatedAt() != formatTime(returnTime) ||
		summary.GetLastFeeCents() != 150 ||
		summary.GetLastLoanId() != loanID ||
		summary.GetLastCopyId() != copyID {
		t.Fatalf("unexpected late fee summary: %+v", summary)
	}
	if len(summary.GetEntries()) != 1 {
		t.Fatalf("expected 1 late fee entry, got %+v", summary.GetEntries())
	}
	entry := summary.GetEntries()[0]
	if entry.GetLoanId() != loanID ||
		entry.GetCopyId() != copyID ||
		entry.GetLateDays() != 3 ||
		entry.GetFeeCents() != 150 ||
		entry.GetAssessedAt() != formatTime(returnTime) {
		t.Fatalf("unexpected late fee entry: %+v", entry)
	}

	copyEntry, entryRes := fetchCopy(t, copyID, patronToken)
	if entryRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", entryRes.status, entryRes.body)
	}
	if copyEntry.GetStatus() != "available" || copyEntry.GetLastLoanId() != loanID || copyEntry.GetLastBorrowerId() != patronID {
		t.Fatalf("unexpected returned copy: %+v", copyEntry)
	}

	// Untraced redelivery probe: reprocessing the same LateFeeAssessed event
	// must not double-count the assessed loan or duplicate ledger entries.
	before := fx.tracker.Count(patronLateFeesHandlerName, untracedTrackerKey)
	event := &publiceventsv1.LateFeeAssessedEvent{
		EventId:    uuid.NewString(),
		PatronId:   patronID,
		LoanId:     loanID,
		CopyId:     copyID,
		LateDays:   3,
		FeeCents:   150,
		AssessedAt: formatTime(returnTime),
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		t.Fatalf("marshal late fee event: %v", err)
	}
	msg := message.NewMessage(uuid.NewString(), payload)
	msg.Metadata.Set("event_id", event.GetEventId())
	if err := fx.app.Broker.Publish(publiceventsv1.TopicLateFeeAssessedV1, msg); err != nil {
		t.Fatalf("publish duplicate late fee event: %v", err)
	}
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, untracedTrackerKey, before+1)

	after, afterRes := fetchPatronLateFees(t, patronID, patronToken)
	if afterRes.status != http.StatusOK {
		t.Fatalf("get late fees after redelivery status %d body %s", afterRes.status, afterRes.body)
	}
	if after.GetTotalFeeCents() != 150 ||
		after.GetAssessedLoans() != 1 ||
		len(after.GetLoanIds()) != 1 ||
		after.GetLoanIds()[0] != loanID ||
		after.GetLastFeeCents() != 150 ||
		after.GetLastLoanId() != loanID ||
		after.GetLastCopyId() != copyID ||
		after.GetUpdatedAt() != formatTime(returnTime) ||
		len(after.GetEntries()) != 1 {
		t.Fatalf("duplicate late fee event mutated summary: %+v", after)
	}
}

func TestReturnSiblingBatch(t *testing.T) {
	resetState(t)
	const flowKey = "return-sibling-batch"

	type sibling struct {
		copyID   string
		loanID   string
		patronID string
		loanDays int
		token    string
	}
	siblings := []*sibling{
		{copyID: uuid.NewString(), loanID: uuid.NewString(), patronID: uuid.NewString(), loanDays: 5},
		{copyID: uuid.NewString(), loanID: uuid.NewString(), patronID: uuid.NewString(), loanDays: 5},
		{copyID: uuid.NewString(), loanID: uuid.NewString(), patronID: uuid.NewString(), loanDays: 1},
	}
	for _, item := range siblings {
		setupCheckedOutCopy(t, item.copyID, item.loanID, item.patronID, item.loanDays)
	}

	returnTime := baseClockTime.Add(5 * 24 * time.Hour)
	fx.clock.Set(returnTime)
	for _, item := range siblings {
		item.token = tokenFor(t, item.patronID, deliveryhttp.RolePatron)
	}

	type siblingResult struct {
		index  int
		result httpResult
		err    error
	}
	results := make(chan siblingResult, len(siblings))
	var wg sync.WaitGroup
	for index, item := range siblings {
		wg.Add(1)
		go func(index int, item *sibling) {
			defer wg.Done()
			res, err := sendJSON(
				http.MethodPost,
				"/v1/copies/"+item.copyID+"/return",
				item.token,
				returnCopyBody{LoanID: item.loanID, PatronID: item.patronID},
				flowKey,
			)
			results <- siblingResult{index: index, result: res, err: err}
		}(index, item)
	}
	wg.Wait()
	close(results)

	for outcome := range results {
		if outcome.err != nil {
			t.Fatalf("sibling return %d transport error: %v", outcome.index, outcome.err)
		}
		if outcome.result.status != http.StatusOK {
			t.Fatalf("sibling return %d status %d body %s", outcome.index, outcome.result.status, outcome.result.body)
		}
	}

	start := time.Now()
	fx.tracker.WaitFor(t, loanReturnedHandlerName, flowKey, len(siblings))
	fx.tracker.WaitFor(t, lateReturnRecordedHandlerName, flowKey, 1)
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, flowKey, 1)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("sibling batch async handlers exceeded 2s freshness SLA: %v", elapsed)
	}
	if got := rawTraceCount(flowKey, "event", "ReservationQueueEmpty"); got != len(siblings) {
		t.Fatalf("expected %d ReservationQueueEmpty trace events for flow %s, got %d", len(siblings), flowKey, got)
	}

	for index, item := range siblings {
		patronToken := tokenFor(t, item.patronID, deliveryhttp.RolePatron)
		assertReservationQueueEmpty(t, item.copyID, patronToken)
		entry, entryRes := fetchCopy(t, item.copyID, patronToken)
		if entryRes.status != http.StatusOK {
			t.Fatalf("sibling %d get copy status %d body %s", index, entryRes.status, entryRes.body)
		}
		if entry.GetStatus() != "available" ||
			entry.GetLastLoanId() != item.loanID ||
			entry.GetLastBorrowerId() != item.patronID ||
			entry.GetReturnedAt() != formatTime(returnTime) {
			t.Fatalf("sibling %d unexpected returned copy: %+v", index, entry)
		}

		summary, summaryRes := fetchPatronLateFees(t, item.patronID, patronToken)
		if summaryRes.status != http.StatusOK {
			t.Fatalf("sibling %d get late fees status %d body %s", index, summaryRes.status, summaryRes.body)
		}
		if index == 2 {
			if summary.GetTotalFeeCents() != 200 ||
				summary.GetAssessedLoans() != 1 ||
				len(summary.GetLoanIds()) != 1 ||
				summary.GetLoanIds()[0] != item.loanID ||
				summary.GetUpdatedAt() != formatTime(returnTime) ||
				summary.GetLastFeeCents() != 200 ||
				summary.GetLastLoanId() != item.loanID ||
				summary.GetLastCopyId() != item.copyID ||
				len(summary.GetEntries()) != 1 {
				t.Fatalf("late sibling unexpected summary: %+v", summary)
			}
			lateEntry := summary.GetEntries()[0]
			if lateEntry.GetLoanId() != item.loanID ||
				lateEntry.GetCopyId() != item.copyID ||
				lateEntry.GetLateDays() != 4 ||
				lateEntry.GetFeeCents() != 200 ||
				lateEntry.GetAssessedAt() != formatTime(returnTime) {
				t.Fatalf("late sibling unexpected entry: %+v", lateEntry)
			}
		} else if summary.GetTotalFeeCents() != 0 ||
			summary.GetAssessedLoans() != 0 ||
			len(summary.GetLoanIds()) != 0 ||
			summary.GetLastFeeCents() != 0 ||
			summary.GetLastLoanId() != "" ||
			summary.GetLastCopyId() != "" ||
			len(summary.GetEntries()) != 0 {
			t.Fatalf("on-time sibling %d unexpected summary: %+v", index, summary)
		}
	}
}

func TestPatronLateFeesMultiLoanLedger(t *testing.T) {
	resetState(t)

	patronID := uuid.NewString()
	firstCopyID := uuid.NewString()
	firstLoanID := uuid.NewString()
	secondCopyID := uuid.NewString()
	secondLoanID := uuid.NewString()

	setupCheckedOutCopy(t, firstCopyID, firstLoanID, patronID, 1)
	setupCheckedOutCopy(t, secondCopyID, secondLoanID, patronID, 1)

	firstReturnTime := baseClockTime.Add(2 * 24 * time.Hour)
	fx.clock.Set(firstReturnTime)
	beforeLoanReturned := fx.tracker.Count(loanReturnedHandlerName, untracedTrackerKey)
	beforeLateReturn := fx.tracker.Count(lateReturnRecordedHandlerName, untracedTrackerKey)
	beforeProjector := fx.tracker.Count(patronLateFeesHandlerName, untracedTrackerKey)
	res := returnCopy(t, firstCopyID, firstLoanID, patronID, "")
	if res.status != http.StatusOK {
		t.Fatalf("first return status %d body %s", res.status, res.body)
	}
	start := time.Now()
	fx.tracker.WaitFor(t, loanReturnedHandlerName, untracedTrackerKey, beforeLoanReturned+1)
	fx.tracker.WaitFor(t, lateReturnRecordedHandlerName, untracedTrackerKey, beforeLateReturn+1)
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, untracedTrackerKey, beforeProjector+1)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("first late return handlers exceeded 2s freshness SLA: %v", elapsed)
	}

	secondReturnTime := baseClockTime.Add(4 * 24 * time.Hour)
	fx.clock.Set(secondReturnTime)
	beforeLoanReturned = fx.tracker.Count(loanReturnedHandlerName, untracedTrackerKey)
	beforeLateReturn = fx.tracker.Count(lateReturnRecordedHandlerName, untracedTrackerKey)
	beforeProjector = fx.tracker.Count(patronLateFeesHandlerName, untracedTrackerKey)
	res = returnCopy(t, secondCopyID, secondLoanID, patronID, "")
	if res.status != http.StatusOK {
		t.Fatalf("second return status %d body %s", res.status, res.body)
	}
	start = time.Now()
	fx.tracker.WaitFor(t, loanReturnedHandlerName, untracedTrackerKey, beforeLoanReturned+1)
	fx.tracker.WaitFor(t, lateReturnRecordedHandlerName, untracedTrackerKey, beforeLateReturn+1)
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, untracedTrackerKey, beforeProjector+1)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("second late return handlers exceeded 2s freshness SLA: %v", elapsed)
	}

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	summary, summaryRes := fetchPatronLateFees(t, patronID, patronToken)
	if summaryRes.status != http.StatusOK {
		t.Fatalf("get late fees status %d body %s", summaryRes.status, summaryRes.body)
	}
	wantLoanIDs := []string{firstLoanID, secondLoanID}
	sort.Strings(wantLoanIDs)
	if summary.GetTotalFeeCents() != 200 ||
		summary.GetAssessedLoans() != 2 ||
		len(summary.GetLoanIds()) != 2 ||
		summary.GetLoanIds()[0] != wantLoanIDs[0] ||
		summary.GetLoanIds()[1] != wantLoanIDs[1] ||
		summary.GetUpdatedAt() != formatTime(secondReturnTime) ||
		summary.GetLastFeeCents() != 150 ||
		summary.GetLastLoanId() != secondLoanID ||
		summary.GetLastCopyId() != secondCopyID ||
		len(summary.GetEntries()) != 2 {
		t.Fatalf("unexpected multi-loan late fee summary: %+v", summary)
	}
	firstEntry := summary.GetEntries()[0]
	if firstEntry.GetLoanId() != firstLoanID ||
		firstEntry.GetCopyId() != firstCopyID ||
		firstEntry.GetLateDays() != 1 ||
		firstEntry.GetFeeCents() != 50 ||
		firstEntry.GetAssessedAt() != formatTime(firstReturnTime) {
		t.Fatalf("unexpected first late fee entry: %+v", firstEntry)
	}
	secondEntry := summary.GetEntries()[1]
	if secondEntry.GetLoanId() != secondLoanID ||
		secondEntry.GetCopyId() != secondCopyID ||
		secondEntry.GetLateDays() != 3 ||
		secondEntry.GetFeeCents() != 150 ||
		secondEntry.GetAssessedAt() != formatTime(secondReturnTime) {
		t.Fatalf("unexpected second late fee entry: %+v", secondEntry)
	}
}

func TestReturnDuplicateNoop(t *testing.T) {
	resetState(t)
	const flowKey = "return-duplicate-noop"

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	setupCheckedOutCopy(t, copyID, loanID, patronID, 3)

	returnTime := baseClockTime.Add(3 * 24 * time.Hour)
	fx.clock.Set(returnTime)
	mustReturnCopySetup(t, copyID, loanID, patronID)

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	before, beforeRes := fetchCopy(t, copyID, patronToken)
	if beforeRes.status != http.StatusOK {
		t.Fatalf("get copy before noop status %d body %s", beforeRes.status, beforeRes.body)
	}

	res := returnCopy(t, copyID, loanID, patronID, flowKey)
	if res.status != http.StatusOK {
		t.Fatalf("duplicate return status %d body %s", res.status, res.body)
	}

	after, afterRes := fetchCopy(t, copyID, patronToken)
	if afterRes.status != http.StatusOK {
		t.Fatalf("get copy after noop status %d body %s", afterRes.status, afterRes.body)
	}
	if after.GetStatus() != "available" ||
		after.GetLastLoanId() != before.GetLastLoanId() ||
		after.GetLastBorrowerId() != before.GetLastBorrowerId() ||
		after.GetReturnedAt() != before.GetReturnedAt() ||
		after.GetUpdatedAt() != before.GetUpdatedAt() {
		t.Fatalf("duplicate return mutated projection: before=%+v after=%+v", before, after)
	}
}

func TestReturnWrongPatronRejected(t *testing.T) {
	resetState(t)
	const flowKey = "return-wrong-patron-rejected"

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	setupCheckedOutCopy(t, copyID, loanID, patronID, 3)

	wrongPatronID := uuid.NewString()
	res := returnCopy(t, copyID, loanID, wrongPatronID, flowKey)
	if res.status != http.StatusConflict {
		t.Fatalf("expected 409 for wrong borrower, got %d body %s", res.status, res.body)
	}
	if !strings.Contains(string(res.body), "wrong borrower or loan") {
		t.Fatalf("expected wrong borrower or loan error, got %s", res.body)
	}
	if got := fx.tracker.Count(loanReturnedHandlerName, flowKey); got != 0 {
		t.Fatalf("rejected return must not dispatch reservation policy, got %d", got)
	}

	entry, entryRes := fetchCopy(t, copyID, tokenFor(t, patronID, deliveryhttp.RolePatron))
	if entryRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", entryRes.status, entryRes.body)
	}
	if entry.GetStatus() != "checked_out" ||
		entry.GetCurrentLoanId() != loanID ||
		entry.GetCurrentPatronId() != patronID {
		t.Fatalf("rejected return mutated copy: %+v", entry)
	}
}
