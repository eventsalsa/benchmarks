//go:build integration

package integrationtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
	httpdelivery "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"

	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
)

func TestAuthEnforcement(t *testing.T) {
	resetDB(t)

	cases := []struct {
		name     string
		method   string
		path     string
		bearer   string
		role     string
		actorID  string
		body     any
		wantCode int
	}{
		{
			name:     "missing bearer token",
			method:   http.MethodPost,
			path:     "/v1/copies",
			role:     httpdelivery.RoleLibrarian,
			actorID:  "librarian-1",
			body:     registerCopyBody("copy-auth"),
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "invalid bearer token",
			method:   http.MethodPost,
			path:     "/v1/copies",
			bearer:   "wrong-token",
			role:     httpdelivery.RoleLibrarian,
			actorID:  "librarian-1",
			body:     registerCopyBody("copy-auth"),
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "missing actor id",
			method:   http.MethodPost,
			path:     "/v1/copies",
			bearer:   testBearerToken,
			role:     httpdelivery.RoleLibrarian,
			body:     registerCopyBody("copy-auth"),
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "invalid role header",
			method:   http.MethodPost,
			path:     "/v1/copies",
			bearer:   testBearerToken,
			role:     "admin",
			actorID:  "librarian-1",
			body:     registerCopyBody("copy-auth"),
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "patron cannot register copy",
			method:   http.MethodPost,
			path:     "/v1/copies",
			bearer:   testBearerToken,
			role:     httpdelivery.RolePatron,
			actorID:  "patron-1",
			body:     registerCopyBody("copy-auth"),
			wantCode: http.StatusForbidden,
		},
		{
			name:     "librarian cannot checkout copy",
			method:   http.MethodPost,
			path:     "/v1/copies/copy-auth/checkout",
			bearer:   testBearerToken,
			role:     httpdelivery.RoleLibrarian,
			actorID:  "librarian-1",
			body:     checkoutCopyBody("loan-auth", "patron-1", checkedOutAtStr, dueAtStr),
			wantCode: http.StatusForbidden,
		},
		{
			name:     "unauthenticated read",
			method:   http.MethodGet,
			path:     "/v1/copies",
			wantCode: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := doRequest(t, tc.method, tc.path, tc.bearer, tc.role, tc.actorID, "", tc.body)
			expectStatus(t, resp, body, tc.wantCode)
		})
	}

	resp, body := authedRequest(
		t, http.MethodGet, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", nil,
	)
	expectStatus(t, resp, body, http.StatusOK)
	list := &queries.CatalogCopyList{}
	if err := protojson.Unmarshal(body, list); err != nil {
		t.Fatalf("decode catalog list: %v", err)
	}
	if len(list.GetCopies()) != 0 {
		t.Fatalf("auth failures must not dispatch commands, found copies: %+v", list.GetCopies())
	}
}

func TestParallelCheckoutRace(t *testing.T) {
	resetDB(t)
	copyID := "copy-race"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "", registerCopyBody(copyID),
	)
	expectStatus(t, resp, body, http.StatusCreated)

	const workers = 6
	type checkoutResult struct {
		loanID string
		status int
		err    error
	}
	results := make([]checkoutResult, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			loanID := fmt.Sprintf("loan-race-%d", idx)
			patronID := fmt.Sprintf("patron-race-%d", idx)
			<-start
			status, err := postCheckout(loanID, copyID, patronID)
			results[idx] = checkoutResult{loanID: loanID, status: status, err: err}
		}(i)
	}
	close(start)
	wg.Wait()

	winner := ""
	for _, res := range results {
		if res.err != nil {
			t.Fatalf("checkout %s failed: %v", res.loanID, res.err)
		}
		switch res.status {
		case http.StatusOK:
			if winner != "" {
				t.Fatalf("multiple concurrent checkouts succeeded: %q and %q", winner, res.loanID)
			}
			winner = res.loanID
		case http.StatusConflict:
		default:
			t.Fatalf("unexpected checkout status %d for %s", res.status, res.loanID)
		}
	}
	if winner == "" {
		t.Fatal("expected exactly one checkout to succeed")
	}

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetStatus() == "checked_out" &&
			v.GetActiveLoanId() == winner &&
			v.GetLastReturnedAt() == ""
	})
}

func postCheckout(loanID, copyID, patronID string) (int, error) {
	raw, err := json.Marshal(checkoutCopyBody(loanID, patronID, checkedOutAtStr, dueAtStr))
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequest(
		http.MethodPost,
		env.server.URL+"/v1/copies/"+copyID+"/checkout",
		bytes.NewReader(raw),
	)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testBearerToken)
	req.Header.Set(httpdelivery.HeaderActorRole, httpdelivery.RolePatron)
	req.Header.Set(httpdelivery.HeaderActorID, patronID)
	resp, err := env.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func TestCatalogProjectionAcceptsNonMonotonicTimestamps(t *testing.T) {
	resetDB(t)
	copyID := "copy-non-monotonic"
	loanID := "loan-non-monotonic"
	registeredAt := "2026-02-10T12:00:00Z"
	checkedOutAt := "2026-02-09T09:00:00Z"
	dueAt := "2026-02-12T09:00:00Z"

	resp, body := authedRequest(
		t, http.MethodPost, "/v1/copies",
		httpdelivery.RoleLibrarian, "librarian-1", "",
		map[string]any{
			"copy_id":       copyID,
			"title":         "Non-monotonic Copy",
			"isbn":          "9780000000002",
			"registered_at": registeredAt,
		},
	)
	expectStatus(t, resp, body, http.StatusCreated)

	resp, body = authedRequest(
		t, http.MethodPost, "/v1/copies/"+copyID+"/checkout",
		httpdelivery.RolePatron, "patron-1", "",
		checkoutCopyBody(loanID, "patron-1", checkedOutAt, dueAt),
	)
	expectStatus(t, resp, body, http.StatusOK)

	awaitCatalogCopy(t, copyID, func(v *queries.CatalogCopyView) bool {
		return v.GetTitle() == "Non-monotonic Copy" &&
			v.GetIsbn() == "9780000000002" &&
			v.GetStatus() == "checked_out" &&
			v.GetActiveLoanId() == loanID &&
			v.GetActivePatronId() == "patron-1" &&
			v.GetDueAt() == dueAt
	})
}

func TestPoisonPayloadRoutesToDLQ(t *testing.T) {
	resetDB(t)

drain:
	for {
		select {
		case <-env.dlqCh:
		default:
			break drain
		}
	}

	probe := newDLQProbeMessage()
	if err := env.app.Publisher().Publish(publicevents.TopicLoanReturned, probe); err != nil {
		t.Fatalf("publish malformed payload: %v", err)
	}

	select {
	case poisoned := <-env.dlqCh:
		if poisoned.UUID != probe.UUID {
			t.Fatalf("expected poisoned message uuid %s, got %s", probe.UUID, poisoned.UUID)
		}
		if !bytes.Equal(poisoned.Payload, probe.Payload) {
			t.Fatalf("expected original poison payload, got %q", string(poisoned.Payload))
		}
		if poisoned.Metadata.Get(middleware.ReasonForPoisonedKey) == "" {
			t.Fatalf("expected %s metadata on poison message", middleware.ReasonForPoisonedKey)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for poison message on lending.dlq")
	}
}
