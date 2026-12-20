//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/messaging"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

func TestEdgeAuth(t *testing.T) {
	resetDB(t)
	baseURL := untracedServer.URL
	cases := []struct {
		name    string
		method  string
		path    string
		role    string
		actorID string
		body    []byte
		want    int
	}{
		{name: "missing headers", method: http.MethodGet, path: "/v1/copies", want: http.StatusUnauthorized},
		{name: "invalid role", method: http.MethodGet, path: "/v1/copies", role: "admin", actorID: "actor-1", want: http.StatusUnauthorized},
		{name: "missing actor id", method: http.MethodGet, path: "/v1/copies", role: "librarian", want: http.StatusUnauthorized},
		{name: "patron list allowed", method: http.MethodGet, path: "/v1/copies", role: "patron", actorID: "patron-1", want: http.StatusOK},
		{name: "librarian list allowed", method: http.MethodGet, path: "/v1/copies", role: "librarian", actorID: "librarian-1", want: http.StatusOK},
		{name: "missing detail auth", method: http.MethodGet, path: "/v1/copies/copy-auth", want: http.StatusUnauthorized},
		{name: "patron cannot catalog", method: http.MethodPost, path: "/v1/copies", role: "patron", actorID: "patron-1", body: []byte(`{}`), want: http.StatusForbidden},
		{name: "librarian cannot checkout", method: http.MethodPost, path: "/v1/copies/copy-auth/checkout", role: "librarian", actorID: "librarian-1", body: []byte(`{}`), want: http.StatusForbidden},
		{name: "librarian cannot patron return", method: http.MethodPost, path: "/v1/copies/copy-auth/return", role: "librarian", actorID: "librarian-1", body: []byte(`{}`), want: http.StatusForbidden},
		{name: "patron cannot clear damaged copy", method: http.MethodPost, path: "/v1/copies/copy-auth/clear-damage", role: "patron", actorID: "patron-1", body: []byte(`{}`), want: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := doRequest(t, baseURL, tc.method, tc.path, tc.role, tc.actorID, "", tc.body)
			if status != tc.want {
				t.Fatalf("%s %s: got status %d, want %d, body=%s", tc.method, tc.path, status, tc.want, string(body))
			}
		})
	}
}

func TestEdgeStrictJSONAndValidation(t *testing.T) {
	resetDB(t)
	baseURL := untracedServer.URL

	validBody, err := json.Marshal(catalogBody("copy-strict"))
	if err != nil {
		t.Fatalf("marshal catalog body: %v", err)
	}
	trailingBody := append(append([]byte{}, validBody...), []byte(` {"copy_id":"copy-trailing"}`)...)
	invalidBodies := []struct {
		name string
		body []byte
	}{
		{name: "empty body", body: []byte("")},
		{name: "whitespace body", body: []byte("   ")},
		{name: "null literal", body: []byte("null")},
		{name: "unknown field", body: []byte(`{"copy_id":"copy-strict","isbn":"i","title":"t","cataloged_at":"2026-01-01T10:00:00Z","cataloged_by":"librarian-1","extra":true}`)},
		{name: "trailing token", body: trailingBody},
		{name: "malformed json", body: []byte(`{"copy_id":`)},
	}
	for _, tc := range invalidBodies {
		t.Run(tc.name, func(t *testing.T) {
			status, body := doRequest(t, baseURL, http.MethodPost, "/v1/copies", "librarian", "librarian-1", "", tc.body)
			if status != http.StatusBadRequest {
				t.Fatalf("got status %d, want 400, body=%s", status, string(body))
			}
		})
	}

	oversizeBody := bytes.Repeat([]byte("x"), (1<<20)+1)
	status, body := doRequest(t, baseURL, http.MethodPost, "/v1/copies", "librarian", "librarian-1", "", oversizeBody)
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize body: status=%d body=%s", status, string(body))
	}

	endpoints := []struct {
		name    string
		path    string
		role    string
		actorID string
	}{
		{name: "checkout", path: "/v1/copies/copy-probe/checkout", role: "patron", actorID: "patron-1"},
		{name: "return", path: "/v1/copies/copy-probe/return", role: "patron", actorID: "patron-1"},
		{name: "clear-damage", path: "/v1/copies/copy-probe/clear-damage", role: "librarian", actorID: "librarian-1"},
	}
	for _, endpoint := range endpoints {
		for _, rawBody := range [][]byte{[]byte("null"), []byte(`{"unknown":true}`)} {
			t.Run(endpoint.name+"/"+string(rawBody), func(t *testing.T) {
				status, body := doRequest(t, baseURL, http.MethodPost, endpoint.path, endpoint.role, endpoint.actorID, "", rawBody)
				if status != http.StatusBadRequest {
					t.Fatalf("got status %d, want 400, body=%s", status, string(body))
				}
			})
		}
	}

	status, body = doRequest(t, baseURL, http.MethodPost, "/v1/copies", "librarian", "librarian-1", "", validBody)
	if status != http.StatusCreated {
		t.Fatalf("valid catalog: status=%d body=%s", status, string(body))
	}
	status, body = doRequest(t, baseURL, http.MethodPost, "/v1/copies", "librarian", "librarian-1", "", validBody)
	if status != http.StatusConflict {
		t.Fatalf("duplicate catalog: status=%d body=%s", status, string(body))
	}

	blankCopy := catalogBody("   ")
	status, body = postJSON(t, baseURL, "/v1/copies", "librarian", "librarian-1", "", blankCopy)
	if status != http.StatusBadRequest {
		t.Fatalf("blank copy_id: status=%d body=%s", status, string(body))
	}

	whitespaceBody := catalogBody("copy-whitespace")
	whitespaceBody["title"] = "   "
	status, body = postJSON(t, baseURL, "/v1/copies", "librarian", "librarian-1", "", whitespaceBody)
	if status != http.StatusBadRequest {
		t.Fatalf("whitespace title: status=%d body=%s", status, string(body))
	}

	claimMismatch := catalogBody("copy-claim")
	claimMismatch["cataloged_by"] = "librarian-2"
	status, body = postJSON(t, baseURL, "/v1/copies", "librarian", "librarian-1", "", claimMismatch)
	if status != http.StatusForbidden {
		t.Fatalf("actor claim mismatch: status=%d body=%s", status, string(body))
	}

	status, body = postJSON(
		t, baseURL, "/v1/copies/missing-copy/checkout", "patron", "patron-1", "",
		checkoutBody("loan-missing", "patron-1"),
	)
	if status != http.StatusNotFound {
		t.Fatalf("uncataloged checkout: status=%d body=%s", status, string(body))
	}

	checkoutCopy(t, baseURL, "", "copy-strict", "loan-strict", "patron-1")
	status, body = postJSON(
		t, baseURL, "/v1/copies/copy-strict/return", "patron", "patron-2", "",
		returnBody("loan-strict", "patron-2", "good"),
	)
	if status != http.StatusConflict {
		t.Fatalf("wrong borrower return: status=%d body=%s", status, string(body))
	}
	view := waitForCopyStatus(t, baseURL, "copy-strict", "checked_out")
	if view.ActiveLoanID != "loan-strict" || view.BorrowerID != "patron-1" {
		t.Fatalf("rejected wrong-borrower return changed state: %+v", view)
	}
}

func TestEdgeBlankCopyIDPathRejected(t *testing.T) {
	resetDB(t)
	baseURL := untracedServer.URL
	cases := []struct {
		name    string
		path    string
		role    string
		actorID string
		body    any
	}{
		{name: "checkout", path: "/v1/copies/%20/checkout", role: "patron", actorID: "patron-1", body: checkoutBody("loan-blank", "patron-1")},
		{name: "return", path: "/v1/copies/%20/return", role: "patron", actorID: "patron-1", body: returnBody("loan-blank", "patron-1", "good")},
		{name: "clear-damage", path: "/v1/copies/%20/clear-damage", role: "librarian", actorID: "librarian-1", body: clearDamagedBody()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := postJSON(t, baseURL, tc.path, tc.role, tc.actorID, "", tc.body)
			if status != http.StatusBadRequest {
				t.Fatalf("blank path copy_id: status=%d body=%s", status, string(body))
			}
		})
	}
}

func TestEdgeClearDamagedCopy(t *testing.T) {
	resetDB(t)
	baseURL := untracedServer.URL
	const copyID = "copy-clear-edge"
	catalogCopy(t, baseURL, "", copyID)

	status, body := postJSON(
		t, baseURL, "/v1/copies/"+copyID+"/clear-damage", "librarian", "librarian-1", "",
		clearDamagedBody(),
	)
	if status != http.StatusConflict {
		t.Fatalf("clear available copy: status=%d body=%s", status, string(body))
	}

	status, body = postJSON(
		t, baseURL, "/v1/copies/missing-clear/clear-damage", "librarian", "librarian-1", "",
		clearDamagedBody(),
	)
	if status != http.StatusNotFound {
		t.Fatalf("clear missing copy: status=%d body=%s", status, string(body))
	}

	mismatch := clearDamagedBody()
	mismatch["cleared_by"] = "librarian-2"
	status, body = postJSON(
		t, baseURL, "/v1/copies/"+copyID+"/clear-damage", "librarian", "librarian-1", "",
		mismatch,
	)
	if status != http.StatusForbidden {
		t.Fatalf("clear damage actor mismatch: status=%d body=%s", status, string(body))
	}
}

func TestEdgeDeskReturnRouteRetired(t *testing.T) {
	status, body := doRequest(
		t, untracedServer.URL, http.MethodPost, "/v1/copies/copy-retired/desk-return",
		"librarian", "librarian-1", "", []byte(`{}`),
	)
	if status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
		t.Fatalf("retired desk-return route: status=%d body=%s", status, string(body))
	}
}

type checkoutAttempt struct {
	loanID string
	status int
	body   []byte
	err    error
}

func rawCheckout(baseURL, copyID, loanID, patronID string) checkoutAttempt {
	payload, err := json.Marshal(checkoutBody(loanID, patronID))
	if err != nil {
		return checkoutAttempt{loanID: loanID, err: err}
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/copies/"+copyID+"/checkout", bytes.NewReader(payload))
	if err != nil {
		return checkoutAttempt{loanID: loanID, err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(headerActorRole, "patron")
	req.Header.Set(headerActorID, patronID)
	resp, err := testHTTPClient.Do(req)
	if err != nil {
		return checkoutAttempt{loanID: loanID, err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	body, readErr := io.ReadAll(resp.Body)
	return checkoutAttempt{loanID: loanID, status: resp.StatusCode, body: body, err: readErr}
}

func TestEdgeConcurrentCheckoutOCC(t *testing.T) {
	resetDB(t)
	const copyID = "copy-occ"
	catalogCopy(t, untracedServer.URL, "", copyID)

	ctx := context.Background()
	lockTx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin lock tx: %v", err)
	}
	defer func() { _ = lockTx.Rollback(context.Background()) }()
	var lockedCopyID string
	err = lockTx.QueryRow(
		ctx,
		`SELECT copy_id FROM lending.loan_copies WHERE copy_id = $1 FOR UPDATE`,
		copyID,
	).Scan(&lockedCopyID)
	if err != nil {
		t.Fatalf("lock copy row: %v", err)
	}

	attempts := []struct {
		loanID   string
		patronID string
	}{
		{loanID: "loan-occ-a", patronID: "patron-a"},
		{loanID: "loan-occ-b", patronID: "patron-b"},
	}
	results := make(chan checkoutAttempt, len(attempts))
	start := make(chan struct{})
	for _, attempt := range attempts {
		go func(loanID, patronID string) {
			<-start
			results <- rawCheckout(untracedServer.URL, copyID, loanID, patronID)
		}(attempt.loanID, attempt.patronID)
	}
	close(start)
	time.Sleep(150 * time.Millisecond)
	if err := lockTx.Rollback(ctx); err != nil {
		t.Fatalf("release copy row lock: %v", err)
	}

	got := make([]checkoutAttempt, 0, len(attempts))
	for range attempts {
		select {
		case res := <-results:
			got = append(got, res)
		case <-time.After(10 * time.Second):
			t.Fatal("timed out waiting for concurrent checkout")
		}
	}

	var winner string
	var okCount, conflictCount int
	for _, res := range got {
		if res.err != nil {
			t.Fatalf("checkout %s request error: %v", res.loanID, res.err)
		}
		switch res.status {
		case http.StatusOK:
			okCount++
			winner = res.loanID
		case http.StatusConflict:
			conflictCount++
		default:
			t.Fatalf("checkout %s unexpected status %d body=%s", res.loanID, res.status, string(res.body))
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("expected one 200 and one 409, got ok=%d conflict=%d results=%+v", okCount, conflictCount, got)
	}
	status, view, body := fetchCopy(t, untracedServer.URL, copyID)
	if status != http.StatusOK || view.Status != "checked_out" || view.ActiveLoanID != winner {
		t.Fatalf("unexpected view after concurrent checkout: status=%d view=%+v body=%s", status, view, string(body))
	}
}

func seedPendingInspectionCopy(t *testing.T, copyID, loanID string) {
	t.Helper()
	_, err := testPool.Exec(
		context.Background(),
		`INSERT INTO lending.loan_copies (
			copy_id, version, isbn, title, status, active_loan_id, borrower_id,
			last_returned_loan_id, last_return_condition, quarantine_reason,
			cataloged_by, updated_at
		) VALUES ($1, 1, 'isbn-seed', 'Seed Title', 'pending_inspection', NULL, NULL, $2, 'good', NULL, 'librarian-seed', $3)`,
		copyID, loanID, time.Now().UTC(),
	)
	if err != nil {
		t.Fatalf("seed pending copy: %v", err)
	}
}

func publishLoanReturned(t *testing.T, msgUUID, payload, eventID, traceID string) {
	t.Helper()
	msg := message.NewMessage(msgUUID, []byte(payload))
	msg.Metadata.Set(messaging.MetadataEventID, eventID)
	msg.Metadata.Set(messaging.MetadataTraceID, traceID)
	msg.Metadata.Set(messaging.MetadataEventType, "LoanReturned")
	if err := untracedApp.Broker().Publish(publiceventsv1.TopicLoanReturnedV1, msg); err != nil {
		t.Fatalf("publish LoanReturned %q: %v", msgUUID, err)
	}
}

func TestEdgeDuplicateLoanReturnedDeliveryIsIdempotent(t *testing.T) {
	resetDB(t)
	resetHandlerProbes()
	const (
		copyID = "copy-dup-valid"
		loanID = "loan-dup-valid"
	)
	seedPendingInspectionCopy(t, copyID, loanID)
	payload := `{"copy_id":"copy-dup-valid","loan_id":"loan-dup-valid","returned_by":"patron-1","condition":"good","returned_at":"2026-01-10T10:00:00Z"}`

	publishLoanReturned(t, "dup-msg-1", payload, "evt-dup-1", "trace-dup")
	waitForHandlerDone(t, 1)
	if failed := untracedHandlerFailed.Load(); failed != 0 {
		t.Fatalf("first delivery failed: %d", failed)
	}
	first := waitForCopyStatus(t, untracedServer.URL, copyID, "available")

	publishLoanReturned(t, "dup-msg-2", payload, "evt-dup-1", "trace-dup")
	waitForHandlerDone(t, 2)
	if failed := untracedHandlerFailed.Load(); failed != 0 {
		t.Fatalf("duplicate delivery failed: %d", failed)
	}
	status, after, body := fetchCopy(t, untracedServer.URL, copyID)
	if status != http.StatusOK || after.Status != "available" || after.Version != first.Version {
		t.Fatalf("duplicate delivery mutated state: status=%d before=%+v after=%+v body=%s", status, first, after, string(body))
	}
}

func TestEdgePoisonMessagesGoToDLQ(t *testing.T) {
	resetDB(t)
	broker := untracedApp.Broker()
	subCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dlqCh, err := broker.Subscribe(subCtx, publiceventsv1.TopicDLQV1)
	if err != nil {
		t.Fatalf("subscribe dlq: %v", err)
	}

	cases := []struct {
		name    string
		payload string
	}{
		{name: "malformed json", payload: `{not-json`},
		{name: "invalid timestamp", payload: `{"copy_id":"copy-1","loan_id":"loan-1","returned_by":"patron-1","condition":"good","returned_at":"not-a-time"}`},
		{name: "invalid condition", payload: `{"copy_id":"copy-1","loan_id":"loan-1","returned_by":"patron-1","condition":"broken","returned_at":"2026-01-10T10:00:00Z"}`},
		{name: "rejected command", payload: `{"copy_id":"missing-copy","loan_id":"missing-loan","returned_by":"patron-1","condition":"good","returned_at":"2026-01-10T10:00:00Z"}`},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetHandlerProbes()
			msgUUID := "poison-message-" + strings.ReplaceAll(tc.name, " ", "-")
			msg := message.NewMessage(msgUUID, []byte(tc.payload))
			msg.Metadata.Set(messaging.MetadataEventID, "evt-poison-"+string(rune('a'+i)))
			msg.Metadata.Set(messaging.MetadataTraceID, "trace-poison")
			if err := broker.Publish(publiceventsv1.TopicLoanReturnedV1, msg); err != nil {
				t.Fatalf("publish poison message: %v", err)
			}

			select {
			case got := <-dlqCh:
				if got.UUID != msgUUID {
					t.Fatalf("unexpected dlq message uuid %q, want %q", got.UUID, msgUUID)
				}
				if got.Metadata.Get(middleware.ReasonForPoisonedKey) == "" {
					t.Fatalf("dlq message missing poison reason metadata: %+v", got.Metadata)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for dlq message")
			}

			waitForHandlerDone(t, 1)
			if calls := untracedHandlerCalls.Load(); calls != 1 {
				t.Fatalf("expected one handler invocation without retries, got %d", calls)
			}
			if failed := untracedHandlerFailed.Load(); failed != 1 {
				t.Fatalf("expected one failed handler invocation, got %d", failed)
			}
		})
	}
}
