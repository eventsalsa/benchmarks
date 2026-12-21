package domain

import (
	"testing"

	"eventsalsa.dev/spectest"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

func validQueue() QueuePayout {
	return QueuePayout{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		QueuedAt:    "2026-01-01T12:00:00Z",
	}
}

func queuedEvent() eventsv2.PayoutQueued {
	c := validQueue()
	return eventsv2.PayoutQueued{
		PayoutID:    c.PayoutID,
		ExpenseID:   c.ExpenseID,
		EmployeeID:  c.EmployeeID,
		AmountCents: c.AmountCents,
		Currency:    c.Currency,
		CostCenter:  "GENERAL",
		QueuedAt:    c.QueuedAt,
	}
}

func validExecuted() RecordPayoutExecuted {
	return RecordPayoutExecuted{
		PayoutID:   "payout-exp-1",
		GatewayRef: "bank-ref-1",
		ExecutedAt: "2026-01-01T12:00:05Z",
	}
}

func executedEvent() eventsv1.PayoutExecuted {
	c := validExecuted()
	return eventsv1.PayoutExecuted{
		PayoutID:   c.PayoutID,
		ExpenseID:  "exp-1",
		GatewayRef: c.GatewayRef,
		ExecutedAt: c.ExecutedAt,
	}
}

func validFailed() RecordPayoutFailed {
	return RecordPayoutFailed{
		PayoutID: "payout-exp-1",
		Reason:   "account closed",
		FailedAt: "2026-01-01T12:00:05Z",
	}
}

func failedEvent() eventsv1.PayoutFailed {
	c := validFailed()
	return eventsv1.PayoutFailed{
		PayoutID:  c.PayoutID,
		ExpenseID: "exp-1",
		Reason:    c.Reason,
		FailedAt:  c.FailedAt,
	}
}

func validRetry() RetryPayout {
	return RetryPayout{
		PayoutID: "payout-exp-1",
		QueuedAt: "2026-01-02T00:00:00Z",
	}
}

// Rule 1: ExpenseApprovedPayoutPolicy deterministically maps an ExpenseApprovedContract to
// QueuePayout with payout_id = "payout-" + expense_id.
func TestPayoutRule1_ExpenseApprovedPolicy(t *testing.T) {
	contract := ExpenseApprovedContract{
		ExpenseID:   "exp-42",
		EmployeeID:  "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 9900,
		Currency:    "EUR",
		CostCenter:  "TREASURY-OPS",
		ApprovedAt:  "2026-02-01T09:00:00Z",
	}

	policy := ExpenseApprovedPayoutPolicy{}
	if policy.Name() != "ExpenseApprovedPayoutPolicy" {
		t.Fatalf("policy name = %q, want ExpenseApprovedPayoutPolicy", policy.Name())
	}
	cmd := policy.Decide(contract, contract.ApprovedAt)
	want := QueuePayout{
		PayoutID:    "payout-exp-42",
		ExpenseID:   "exp-42",
		EmployeeID:  "emp-1",
		AmountCents: 9900,
		Currency:    "EUR",
		CostCenter:  "TREASURY-OPS",
		QueuedAt:    "2026-02-01T09:00:00Z",
	}
	if cmd != want {
		t.Fatalf("policy command = %#v, want %#v", cmd, want)
	}
	if again := policy.Decide(contract, contract.ApprovedAt); again != cmd {
		t.Fatalf("policy is not deterministic: %#v vs %#v", again, cmd)
	}

	t.Run("policy output queues a payout", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When(cmd.PayoutID, cmd, DecideQueuePayout).
			Then(eventsv2.PayoutQueued{
				PayoutID:    "payout-exp-42",
				ExpenseID:   "exp-42",
				EmployeeID:  "emp-1",
				AmountCents: 9900,
				Currency:    "EUR",
				CostCenter:  "TREASURY-OPS",
				QueuedAt:    "2026-02-01T09:00:00Z",
			})
	})
}

// Rule 2: QueuePayout validates required fields, positive amount, and supported currency.
func TestPayoutRule2_QueueValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*QueuePayout)
		want   error
	}{
		{"empty payout id", func(c *QueuePayout) { c.PayoutID = "" }, ErrInvalidPayoutID},
		{"blank payout id", func(c *QueuePayout) { c.PayoutID = "  " }, ErrInvalidPayoutID},
		{"empty expense id", func(c *QueuePayout) { c.ExpenseID = "" }, ErrInvalidExpenseID},
		{"empty employee id", func(c *QueuePayout) { c.EmployeeID = "" }, ErrInvalidEmployeeID},
		{"zero amount", func(c *QueuePayout) { c.AmountCents = 0 }, ErrAmountMustBePositive},
		{"negative amount", func(c *QueuePayout) { c.AmountCents = -100 }, ErrAmountMustBePositive},
		{"unsupported currency", func(c *QueuePayout) { c.Currency = "JPY" }, ErrUnsupportedCurrency},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validQueue()
			tc.mutate(&cmd)
			spectest.For(t, Initial, Evolve).
				When("payout-exp-1", cmd, DecideQueuePayout).
				ThenErrorIs(tc.want)
		})
	}

	for _, currency := range []string{"USD", "EUR", "GBP"} {
		t.Run("accepts "+currency, func(t *testing.T) {
			cmd := validQueue()
			cmd.Currency = currency
			want := queuedEvent()
			want.Currency = currency
			spectest.For(t, Initial, Evolve).
				When("payout-exp-1", cmd, DecideQueuePayout).
				Then(want)
		})
	}
}

// Rule 3: QueuePayout on an already initialized payout is an idempotent no-op.
func TestPayoutRule3_QueueIdempotency(t *testing.T) {
	histories := []struct {
		name   string
		events []Event
	}{
		{"queued", []Event{queuedEvent()}},
		{"executed", []Event{queuedEvent(), executedEvent()}},
		{"failed", []Event{queuedEvent(), failedEvent()}},
	}
	for _, h := range histories {
		t.Run(h.name, func(t *testing.T) {
			spectest.For(t, Initial, Evolve).
				Given(h.events...).
				When("payout-exp-1", validQueue(), DecideQueuePayout).
				ThenNoEvents()
		})
	}

	t.Run("duplicate delivery with different payload still no-ops", func(t *testing.T) {
		cmd := validQueue()
		cmd.AmountCents = 99999
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", cmd, DecideQueuePayout).
			ThenNoEvents()
	})
}

// Rule 4: Bank gateway outcomes dispatch RecordPayoutExecuted or RecordPayoutFailed.
// (HTTP transport and 5xx retry classification live in payouts/infra.)
func TestPayoutRule4_GatewayOutcomeDispatchTargets(t *testing.T) {
	t.Run("success dispatches RecordPayoutExecuted", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", validExecuted(), DecideRecordPayoutExecuted).
			Then(executedEvent())
	})

	t.Run("decline dispatches RecordPayoutFailed", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", validFailed(), DecideRecordPayoutFailed).
			Then(failedEvent())
	})
}

// Rule 5: RecordPayoutExecuted requires an existing payout and gateway reference; rejects
// failed payouts and conflicting execution references.
func TestPayoutRule5_RecordExecuted(t *testing.T) {
	t.Run("missing payout", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("payout-exp-1", validExecuted(), DecideRecordPayoutExecuted).
			ThenErrorIs(ErrPayoutNotFound)
	})

	t.Run("blank gateway ref", func(t *testing.T) {
		cmd := validExecuted()
		cmd.GatewayRef = "  "
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", cmd, DecideRecordPayoutExecuted).
			ThenErrorIs(ErrGatewayRefRequired)
	})

	t.Run("already failed", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), failedEvent()).
			When("payout-exp-1", validExecuted(), DecideRecordPayoutExecuted).
			ThenErrorIs(ErrPayoutAlreadyFailed)
	})

	t.Run("same gateway ref is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), executedEvent()).
			When("payout-exp-1", validExecuted(), DecideRecordPayoutExecuted).
			ThenNoEvents()
	})

	t.Run("conflicting gateway ref rejects", func(t *testing.T) {
		cmd := validExecuted()
		cmd.GatewayRef = "bank-ref-2"
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), executedEvent()).
			When("payout-exp-1", cmd, DecideRecordPayoutExecuted).
			ThenErrorIs(ErrPayoutAlreadyExecuted)
	})

	t.Run("queued payout executes", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", validExecuted(), DecideRecordPayoutExecuted).
			Then(executedEvent())
	})
}

// Rule 6: RecordPayoutFailed requires an existing payout and reason; rejects executed payouts
// and conflicting failure reasons.
func TestPayoutRule6_RecordFailed(t *testing.T) {
	t.Run("missing payout", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("payout-exp-1", validFailed(), DecideRecordPayoutFailed).
			ThenErrorIs(ErrPayoutNotFound)
	})

	t.Run("blank reason", func(t *testing.T) {
		cmd := validFailed()
		cmd.Reason = "   "
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", cmd, DecideRecordPayoutFailed).
			ThenErrorIs(ErrFailureReasonRequired)
	})

	t.Run("already executed", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), executedEvent()).
			When("payout-exp-1", validFailed(), DecideRecordPayoutFailed).
			ThenErrorIs(ErrPayoutAlreadyExecuted)
	})

	t.Run("same reason is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), failedEvent()).
			When("payout-exp-1", validFailed(), DecideRecordPayoutFailed).
			ThenNoEvents()
	})

	t.Run("conflicting reason rejects", func(t *testing.T) {
		cmd := validFailed()
		cmd.Reason = "insufficient funds"
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), failedEvent()).
			When("payout-exp-1", cmd, DecideRecordPayoutFailed).
			ThenErrorIs(ErrPayoutAlreadyFailed)
	})

	t.Run("queued payout fails", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", validFailed(), DecideRecordPayoutFailed).
			Then(failedEvent())
	})
}

// Rule 7: RetryPayout requires an existing payout, re-queues Failed payouts, and no-ops
// Queued or Executed payouts.
func TestPayoutRule7_RetryPayout(t *testing.T) {
	t.Run("missing payout", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("payout-exp-1", validRetry(), DecideRetryPayout).
			ThenErrorIs(ErrPayoutNotFound)
	})

	t.Run("failed payout emits new PayoutQueued", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), failedEvent()).
			When("payout-exp-1", validRetry(), DecideRetryPayout).
			Then(eventsv2.PayoutQueued{
				PayoutID:    "payout-exp-1",
				ExpenseID:   "exp-1",
				EmployeeID:  "emp-1",
				AmountCents: 12500,
				Currency:    "USD",
				CostCenter:  "GENERAL",
				QueuedAt:    "2026-01-02T00:00:00Z",
			}).
			ThenState(func(state Payout) {
				if state.Status != StatusQueued {
					t.Fatalf("status after retry = %q, want %q", state.Status, StatusQueued)
				}
				if state.FailureReason != "" || state.FailedAt != "" {
					t.Fatalf("stale failure fields after retry: %#v", state)
				}
			})
	})

	t.Run("queued payout is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent()).
			When("payout-exp-1", validRetry(), DecideRetryPayout).
			ThenNoEvents()
	})

	t.Run("executed payout is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(queuedEvent(), executedEvent()).
			When("payout-exp-1", validRetry(), DecideRetryPayout).
			ThenNoEvents()
	})
}
