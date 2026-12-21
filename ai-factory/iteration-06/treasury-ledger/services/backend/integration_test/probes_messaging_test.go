//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/bootstrap"
	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	expenseeventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/events/v2"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

func TestProbeDuplicateContractDeliveryIdempotency(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusOK)
	var rawPublisher message.Publisher
	var deliveries atomic.Int64
	app := startUntracedApp(t, true, gateway.URL(), func(hooks *bootstrap.Hooks) {
		hooks.OnBroker = func(pub message.Publisher, _ message.Subscriber) {
			rawPublisher = pub
		}
		hooks.WrapInboundHandler = func(next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc {
			return func(msg *message.Message) error {
				err := next(msg)
				deliveries.Add(1)
				return err
			}
		}
	})
	_ = app

	expenseID := "exp-dup-contract"
	payoutID := "payout-" + expenseID
	payload, err := proto.Marshal(&expenseeventsv2.ExpenseApproved{
		ExpenseId:   expenseID,
		EmployeeId:  "emp-1",
		ApproverId:  "mgr-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "GENERAL",
		ApprovedAt:  "2026-01-01T12:00:00Z",
	})
	if err != nil {
		t.Fatalf("proto.Marshal: %v", err)
	}
	eventID := uuid.New().String()
	traceID := uuid.New().String()
	publish := func() {
		msg := message.NewMessage(uuid.New().String(), payload)
		msg.Metadata.Set("event_id", eventID)
		msg.Metadata.Set("trace_id", traceID)
		if pubErr := rawPublisher.Publish(expensespublic.ExpenseApprovedV2Topic, msg); pubErr != nil {
			t.Fatalf("publish contract: %v", pubErr)
		}
	}

	publish()
	waitForPayoutStatus(t, payoutID, "Executed", journeyWait)
	publish()

	deadline := time.Now().Add(journeyWait)
	for deliveries.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("contract deliveries = %d, want 2", deliveries.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
	queued := queryCount(t,
		`SELECT count(*) FROM payouts.events WHERE stream_id = $1 AND event_type = 'PayoutQueued'`, payoutID)
	if queued != 1 {
		t.Fatalf("PayoutQueued events = %d, want 1", queued)
	}
	if calls := gateway.Calls(); calls != 1 {
		t.Fatalf("bank gateway calls = %d, want 1", calls)
	}
}

func TestProbeGateway5xxRetriesAndDeadLetter(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusServiceUnavailable)
	app := startUntracedApp(t, true, gateway.URL(), nil)
	client := newAPIClient(startHTTPServer(t, app, ""))
	expenseID := "exp-5xx-1"
	payoutID := "payout-" + expenseID

	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 12500, "USD", "Transient"),
		http.StatusNoContent, nil)
	requireStatus(t, "approve", client.approveExpense(t, expenseID, "mgr-1"), http.StatusNoContent, nil)

	waitForCountAtLeast(t, "payout dead letter",
		`SELECT count(*) FROM payouts.consumer_dead_letters
		 WHERE handler_name = $1 AND event_type = 'PayoutQueued' AND stream_id = $2`,
		1, 15*time.Second, payoutspublic.BankPayoutPolicyName, payoutID)

	if attempts := gateway.Calls(); attempts != 4 {
		t.Fatalf("bank gateway attempts = %d, want exactly 4 (1 initial + 3 retries)", attempts)
	}
	deadLetterErr := queryString(t,
		`SELECT error FROM payouts.consumer_dead_letters
		 WHERE handler_name = $1 AND event_type = 'PayoutQueued' AND stream_id = $2
		 ORDER BY id DESC LIMIT 1`,
		payoutspublic.BankPayoutPolicyName, payoutID)
	if !strings.Contains(deadLetterErr, "retryable") {
		t.Fatalf("dead letter error = %q, want retryable failure", deadLetterErr)
	}
	waitForPayoutStatus(t, payoutID, "Queued", 5*time.Second)
}

func TestProbeMalformedContractRoutedToDLQ(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusOK)
	var rawPublisher message.Publisher
	var rawSubscriber message.Subscriber
	app := startUntracedApp(t, true, gateway.URL(), func(hooks *bootstrap.Hooks) {
		hooks.OnBroker = func(pub message.Publisher, sub message.Subscriber) {
			rawPublisher = pub
			rawSubscriber = sub
		}
	})
	_ = app

	subscribeCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dlqCh, err := rawSubscriber.Subscribe(subscribeCtx, payoutspublic.DLQTopic)
	if err != nil {
		t.Fatalf("subscribe DLQ: %v", err)
	}
	malformed := []byte("not-a-valid-expense-approved-protobuf")
	msg := message.NewMessage(uuid.New().String(), malformed)
	if err := rawPublisher.Publish(expensespublic.ExpenseApprovedV2Topic, msg); err != nil {
		t.Fatalf("publish malformed contract: %v", err)
	}

	select {
	case dlqMsg := <-dlqCh:
		if dlqMsg == nil {
			t.Fatal("received nil DLQ message")
		}
		if string(dlqMsg.Payload) != string(malformed) {
			t.Fatalf("DLQ payload = %q, want %q", string(dlqMsg.Payload), string(malformed))
		}
		dlqMsg.Ack()
	case <-time.After(journeyWait):
		t.Fatal("timed out waiting for malformed contract on payouts.dlq")
	}
	if events := queryCount(t, `SELECT count(*) FROM payouts.events`); events != 0 {
		t.Fatalf("payout events = %d, want 0", events)
	}
}
