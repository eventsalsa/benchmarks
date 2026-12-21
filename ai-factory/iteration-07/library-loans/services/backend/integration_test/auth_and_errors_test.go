//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"

	persist "eventsalsa.dev/cqrs/persistence"

	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	publiceventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
	deliveryhttp "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

func TestAuthFailuresAndForbiddenRoutes(t *testing.T) {
	resetState(t)

	librarianToken := tokenFor(t, uuid.NewString(), deliveryhttp.RoleLibrarian)
	patronID := uuid.NewString()
	patronToken := tokenFor(t, patronID, deliveryhttp.RolePatron)
	copyID := uuid.NewString()
	registerBody := registerCopyBody{CopyID: copyID, ISBN: "9780131103627", Title: "Auth Probe Copy"}

	missingToken := doJSON(t, http.MethodPost, "/v1/copies", "", registerBody, "")
	if missingToken.status != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d body %s", missingToken.status, missingToken.body)
	}

	invalidToken := doJSON(t, http.MethodPost, "/v1/copies", "not-a-valid-token", registerBody, "")
	if invalidToken.status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid token, got %d body %s", invalidToken.status, invalidToken.body)
	}

	tamperedToken, err := deliveryhttp.SignToken([]byte("wrong-secret"), uuid.NewString(), deliveryhttp.RoleLibrarian, fx.clock.Now(), time.Hour)
	if err != nil {
		t.Fatalf("sign tampered token: %v", err)
	}
	tampered := doJSON(t, http.MethodPost, "/v1/copies", tamperedToken, registerBody, "")
	if tampered.status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong signature, got %d body %s", tampered.status, tampered.body)
	}

	expiredToken, err := deliveryhttp.SignToken(
		fx.secret,
		uuid.NewString(),
		deliveryhttp.RoleLibrarian,
		fx.clock.Now().Add(-2*time.Hour),
		time.Hour,
	)
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}
	expired := doJSON(t, http.MethodPost, "/v1/copies", expiredToken, registerBody, "")
	if expired.status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired token, got %d body %s", expired.status, expired.body)
	}

	forbidden := doJSON(t, http.MethodPost, "/v1/copies", patronToken, registerBody, "")
	if forbidden.status != http.StatusForbidden {
		t.Fatalf("expected 403 for patron on librarian route, got %d body %s", forbidden.status, forbidden.body)
	}

	otherPatronID := uuid.NewString()
	forbiddenSummary := doJSON(
		t,
		http.MethodGet,
		"/v1/patrons/"+otherPatronID+"/late-fees",
		patronToken,
		nil,
		"",
	)
	if forbiddenSummary.status != http.StatusForbidden {
		t.Fatalf("expected 403 for other patron late fees, got %d body %s", forbiddenSummary.status, forbiddenSummary.body)
	}

	_, getRes := fetchCopy(t, copyID, librarianToken)
	if getRes.status != http.StatusNotFound {
		t.Fatalf("expected rejected register to leave copy absent, got %d body %s", getRes.status, getRes.body)
	}
}

func TestErrorMappingAndValidation(t *testing.T) {
	resetState(t)

	librarianToken := tokenFor(t, uuid.NewString(), deliveryhttp.RoleLibrarian)

	missingCopy, missingRes := fetchCopy(t, uuid.NewString(), librarianToken)
	if missingCopy != nil || missingRes.status != http.StatusNotFound {
		t.Fatalf("expected 404 for missing copy, got %d body %s", missingRes.status, missingRes.body)
	}

	invalidCopyID := doJSON(t, http.MethodGet, "/v1/copies/not-a-uuid", librarianToken, nil, "")
	if invalidCopyID.status != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid copy id, got %d body %s", invalidCopyID.status, invalidCopyID.body)
	}

	invalidPatronID := doJSON(t, http.MethodGet, "/v1/patrons/not-a-uuid/late-fees", librarianToken, nil, "")
	if invalidPatronID.status != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid patron id, got %d body %s", invalidPatronID.status, invalidPatronID.body)
	}

	copyID := uuid.NewString()
	patronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Validation Copy")
	invalidDuration := checkoutCopy(t, copyID, uuid.NewString(), patronID, 0, "")
	if invalidDuration.status != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid loan duration, got %d body %s", invalidDuration.status, invalidDuration.body)
	}
}

func TestOCCConflictProbe(t *testing.T) {
	resetState(t)
	ctx := context.Background()

	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "OCC Probe Copy")

	tx, err := fx.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin load tx: %v", err)
	}
	state, version, err := persistence.NewCopyStateRepository(tx).Load(ctx, copyID)
	if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
		t.Fatalf("rollback load tx: %v", rollbackErr)
	}
	if err != nil {
		t.Fatalf("load copy state: %v", err)
	}
	if version != 1 {
		t.Fatalf("expected initial version 1, got %d", version)
	}

	mustCheckoutCopy(t, copyID, loanID, patronID, 5)

	tx2, err := fx.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin stale update tx: %v", err)
	}
	saveErr := persistence.NewCopyStateRepository(tx2).Save(ctx, copyID, version, state)
	if rollbackErr := tx2.Rollback(ctx); rollbackErr != nil {
		t.Fatalf("rollback stale update tx: %v", rollbackErr)
	}
	if !errors.Is(saveErr, persist.ErrConcurrencyConflict) {
		t.Fatalf("expected ErrConcurrencyConflict for stale version update, got %v", saveErr)
	}
}

func TestConcurrentCheckoutResolvesConflictWithoutServerError(t *testing.T) {
	resetState(t)

	copyID := uuid.NewString()
	mustRegisterCopy(t, copyID, "9780131103627", "Concurrent Checkout Copy")

	type contender struct {
		loanID   string
		patronID string
		token    string
	}
	contenders := []contender{
		{loanID: uuid.NewString(), patronID: uuid.NewString()},
		{loanID: uuid.NewString(), patronID: uuid.NewString()},
	}
	for i := range contenders {
		contenders[i].token = tokenFor(t, contenders[i].patronID, deliveryhttp.RolePatron)
	}

	type checkoutOutcome struct {
		status int
		err    error
	}
	outcomes := make(chan checkoutOutcome, len(contenders))
	var wg sync.WaitGroup
	for _, item := range contenders {
		wg.Add(1)
		go func(item contender) {
			defer wg.Done()
			res, err := sendJSON(
				http.MethodPost,
				"/v1/copies/"+copyID+"/checkout",
				item.token,
				checkoutCopyBody{LoanID: item.loanID, PatronID: item.patronID, LoanDays: 5},
				"",
			)
			outcomes <- checkoutOutcome{status: res.status, err: err}
		}(item)
	}
	wg.Wait()
	close(outcomes)

	statusCounts := map[int]int{}
	for outcome := range outcomes {
		if outcome.err != nil {
			t.Fatalf("concurrent checkout transport error: %v", outcome.err)
		}
		statusCounts[outcome.status]++
	}
	if statusCounts[http.StatusOK] != 1 || statusCounts[http.StatusConflict] != 1 {
		t.Fatalf("expected one 200 and one 409, got %v", statusCounts)
	}

	entry, getRes := fetchCopy(t, copyID, contenders[0].token)
	if getRes.status != http.StatusOK {
		t.Fatalf("get copy status %d body %s", getRes.status, getRes.body)
	}
	if entry.GetStatus() != "checked_out" {
		t.Fatalf("expected copy checked out after contention: %+v", entry)
	}
}

func TestOutboxPermanentDecodeFailureRoutesToDLQ(t *testing.T) {
	resetState(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dlqMessages, err := fx.app.Broker.Subscribe(ctx, publiceventsv1.TopicDLQ)
	if err != nil {
		t.Fatalf("subscribe dlq: %v", err)
	}

	malformedPayload := []byte("not-a-protobuf-late-return-recorded-event")
	malformed := message.NewMessage(uuid.NewString(), malformedPayload)
	malformed.Metadata.Set("event_id", uuid.NewString())
	if err := fx.app.Broker.Publish(publiceventsv1.TopicLateReturnRecordedV1, malformed); err != nil {
		t.Fatalf("publish malformed message: %v", err)
	}

	select {
	case dead := <-dlqMessages:
		if dead == nil {
			t.Fatal("received nil message from dlq")
		}
		if !bytes.Equal(dead.Payload, malformedPayload) {
			t.Fatalf("unexpected dlq payload: %q", dead.Payload)
		}
		dead.Ack()
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for permanent decode failure to reach dlq")
	}
}
