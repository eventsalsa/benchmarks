//go:build integration

package integration_test

import (
	"net/http"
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
	returnedEvent := fx.observer.WaitFor(t, loanID, 1)
	if returnedEvent.GetEventId() == "" ||
		returnedEvent.GetCopyId() != copyID ||
		returnedEvent.GetLoanId() != loanID ||
		returnedEvent.GetPatronId() != patronID ||
		returnedEvent.GetReturnedAt() != formatTime(returnTime) ||
		returnedEvent.GetDueAt() != formatTime(returnTime) ||
		returnedEvent.GetLateDays() != 0 {
		t.Fatalf("unexpected LoanReturnedEvent: %+v", returnedEvent)
	}
	if got := fx.tracker.Count(lateReturnRecordedHandlerName, flowKey); got != 0 {
		t.Fatalf("on-time return must not invoke late return subscriber, got %d", got)
	}

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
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
		summary.GetUpdatedAt() != "" {
		t.Fatalf("unexpected on-time late fee summary: %+v", summary)
	}
	summaryMap := decodeBodyMap(t, summaryRes.body)
	for _, key := range []string{"patron_id", "total_fee_cents", "assessed_loans", "loan_ids", "updated_at"} {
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
	returnedEvent := fx.observer.WaitFor(t, loanID, 1)
	if returnedEvent.GetEventId() == "" ||
		returnedEvent.GetCopyId() != copyID ||
		returnedEvent.GetLoanId() != loanID ||
		returnedEvent.GetPatronId() != patronID ||
		returnedEvent.GetReturnedAt() != formatTime(returnTime) ||
		returnedEvent.GetDueAt() != formatTime(dueAt) ||
		returnedEvent.GetLateDays() != 3 {
		t.Fatalf("unexpected LoanReturnedEvent: %+v", returnedEvent)
	}
	fx.tracker.WaitFor(t, lateReturnRecordedHandlerName, flowKey, 1)
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, flowKey, 1)

	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	summary, summaryRes := fetchPatronLateFees(t, patronID, patronToken)
	if summaryRes.status != http.StatusOK {
		t.Fatalf("get late fees status %d body %s", summaryRes.status, summaryRes.body)
	}
	if summary.GetPatronId() != patronID ||
		summary.GetTotalFeeCents() != 150 ||
		summary.GetAssessedLoans() != 1 ||
		len(summary.GetLoanIds()) != 1 ||
		summary.GetLoanIds()[0] != loanID ||
		summary.GetUpdatedAt() != formatTime(returnTime) {
		t.Fatalf("unexpected late fee summary: %+v", summary)
	}

	entry, entryRes := fetchCopy(t, copyID, patronToken)
	if entryRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", entryRes.status, entryRes.body)
	}
	if entry.GetStatus() != "available" || entry.GetLastLoanId() != loanID || entry.GetLastBorrowerId() != patronID {
		t.Fatalf("unexpected returned copy: %+v", entry)
	}

	// Untraced redelivery probe: reprocessing the same LateFeeAssessed event
	// must not double-count the assessed loan.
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
	if after.GetTotalFeeCents() != 150 || after.GetAssessedLoans() != 1 || len(after.GetLoanIds()) != 1 || after.GetLoanIds()[0] != loanID {
		t.Fatalf("duplicate late fee event double-counted: %+v", after)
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

	for index, item := range siblings {
		wantLateDays := int64(0)
		if index == 2 {
			wantLateDays = 4
		}
		wantDue := baseClockTime.Add(time.Duration(item.loanDays) * 24 * time.Hour)
		returnedEvent := fx.observer.WaitFor(t, item.loanID, 1)
		if returnedEvent.GetEventId() == "" ||
			returnedEvent.GetCopyId() != item.copyID ||
			returnedEvent.GetLoanId() != item.loanID ||
			returnedEvent.GetPatronId() != item.patronID ||
			returnedEvent.GetReturnedAt() != formatTime(returnTime) ||
			returnedEvent.GetDueAt() != formatTime(wantDue) ||
			returnedEvent.GetLateDays() != wantLateDays {
			t.Fatalf("sibling %d unexpected LoanReturnedEvent: %+v", index, returnedEvent)
		}
	}
	fx.tracker.WaitFor(t, lateReturnRecordedHandlerName, flowKey, 1)
	fx.tracker.WaitFor(t, patronLateFeesHandlerName, flowKey, 1)

	for index, item := range siblings {
		patronToken := tokenFor(t, item.patronID, deliveryhttp.RolePatron)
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
				summary.GetLoanIds()[0] != item.loanID {
				t.Fatalf("late sibling unexpected summary: %+v", summary)
			}
		} else if summary.GetTotalFeeCents() != 0 || summary.GetAssessedLoans() != 0 || len(summary.GetLoanIds()) != 0 {
			t.Fatalf("on-time sibling %d unexpected summary: %+v", index, summary)
		}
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
