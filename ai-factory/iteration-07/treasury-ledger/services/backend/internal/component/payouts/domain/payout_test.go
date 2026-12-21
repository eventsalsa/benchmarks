package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

func payoutSpec(t *testing.T) *spectest.Spec[domain.Payout, domain.Event] {
	t.Helper()
	return spectest.For(t, domain.Initial, domain.Evolve)
}

func queuedEvent() eventsv2.PayoutQueued {
	return eventsv2.PayoutQueued{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "GENERAL",
	}
}

func legacyQueuedEvent() eventsv1.PayoutQueued {
	return eventsv1.PayoutQueued{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		AmountCents: 12500,
		Currency:    "",
	}
}

func validQueueCommand() domain.QueuePayout {
	return domain.QueuePayout{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", SubmitterID: "emp-1", AmountCents: 12500, Currency: "USD",
	}
}

// Rule 1: ExpenseApprovedPolicy deterministically derives payout_id and defaults blank cost_center to GENERAL.
func TestPayoutRule01_ExpenseApprovedPolicyDeterministicID(t *testing.T) {
	t.Parallel()
	cmd := domain.ExpenseApprovedPolicy(domain.ExpenseApprovedNotice{
		ExpenseID:   "exp-42",
		SubmitterID: "emp-7",
		ApproverID:  "mgr-9",
		AmountCents: 9900,
		Currency:    "EUR",
		CostCenter:  "  ",
	})
	if cmd.PayoutID != "payout-exp-42" || cmd.ExpenseID != "exp-42" || cmd.SubmitterID != "emp-7" ||
		cmd.AmountCents != 9900 || cmd.Currency != "EUR" || cmd.CostCenter != "GENERAL" {
		t.Fatalf("unexpected policy command: %+v", cmd)
	}

	scoped := domain.ExpenseApprovedPolicy(domain.ExpenseApprovedNotice{
		ExpenseID:   "exp-43",
		SubmitterID: "emp-7",
		ApproverID:  "mgr-9",
		AmountCents: 9900,
		Currency:    "EUR",
		CostCenter:  " ENG-42 ",
	})
	if scoped.CostCenter != "ENG-42" {
		t.Fatalf("policy cost_center = %q, want ENG-42", scoped.CostCenter)
	}
}

// Rule 2: QueuePayout validates attributes, defaults blank cost_center to GENERAL, and emits PayoutQueued v2.
func TestPayoutRule02_QueueValidation(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)
	valid := validQueueCommand()

	invalid := []domain.QueuePayout{
		{PayoutID: "", ExpenseID: "exp-1", SubmitterID: "emp-1", AmountCents: 1, Currency: "USD"},
		{PayoutID: "p", ExpenseID: "", SubmitterID: "emp-1", AmountCents: 1, Currency: "USD"},
		{PayoutID: "p", ExpenseID: "exp-1", SubmitterID: "", AmountCents: 1, Currency: "USD"},
		{PayoutID: "p", ExpenseID: "exp-1", SubmitterID: "emp-1", AmountCents: 0, Currency: "USD"},
		{PayoutID: "p", ExpenseID: "exp-1", SubmitterID: "emp-1", AmountCents: 1, Currency: "usd"},
		{PayoutID: "p", ExpenseID: "exp-1", SubmitterID: "emp-1", AmountCents: 1, Currency: "US"},
	}
	for _, cmd := range invalid {
		spec.When("payout-exp-1", cmd, domain.DecideQueuePayout).ThenErrorIs(domain.ErrInvalidPayout)
	}

	spec.When("payout-exp-1", valid, domain.DecideQueuePayout).
		Then(queuedEvent()).
		ThenState(func(state domain.Payout) {
			if state.Status != domain.StatusQueued || state.AttemptCount != 1 || state.AmountCents != 12500 ||
				state.CostCenter != "GENERAL" {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	explicit := valid
	explicit.CostCenter = "  ENG-42  "
	spec.When("payout-exp-1", explicit, domain.DecideQueuePayout).
		Then(eventsv2.PayoutQueued{
			PayoutID: "payout-exp-1", ExpenseID: "exp-1", SubmitterID: "emp-1",
			AmountCents: 12500, Currency: "USD", CostCenter: "ENG-42",
		})
}

// Rule 3: identical QueuePayout replay with normalized cost_center is a no-op; conflicting replay is rejected.
func TestPayoutRule03_QueueIdempotencyAndConflict(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)
	valid := validQueueCommand()

	spec.Given(queuedEvent()).
		When("payout-exp-1", valid, domain.DecideQueuePayout).
		ThenNoEvents()

	normalized := valid
	normalized.CostCenter = "  GENERAL  "
	spec.Given(queuedEvent()).
		When("payout-exp-1", normalized, domain.DecideQueuePayout).
		ThenNoEvents()

	conflicts := []domain.QueuePayout{
		func() domain.QueuePayout { c := valid; c.ExpenseID = "exp-2"; return c }(),
		func() domain.QueuePayout { c := valid; c.SubmitterID = "emp-2"; return c }(),
		func() domain.QueuePayout { c := valid; c.AmountCents = 1; return c }(),
		func() domain.QueuePayout { c := valid; c.Currency = "EUR"; return c }(),
		func() domain.QueuePayout { c := valid; c.CostCenter = "ENG-42"; return c }(),
	}
	for _, conflicting := range conflicts {
		spec.Given(queuedEvent()).
			When("payout-exp-1", conflicting, domain.DecideQueuePayout).
			ThenErrorIs(domain.ErrInvalidPayout)
	}
}

// Rule 4: PayoutQueued v2 upcasts historical v1 events with deterministic currency and cost-center defaults.
func TestPayoutRule04_PayoutQueuedV2UpcastsV1(t *testing.T) {
	t.Parallel()
	legacy := legacyQueuedEvent()
	upcasted := eventsv2.UpcastFrom(legacy)
	if upcasted.Currency != "USD" || upcasted.CostCenter != "GENERAL" {
		t.Fatalf("upcasted legacy event = %+v, want currency USD and cost_center GENERAL", upcasted)
	}
	withCurrency := eventsv2.UpcastFrom(eventsv1.PayoutQueued{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", SubmitterID: "emp-1",
		AmountCents: 12500, Currency: "EUR",
	})
	if withCurrency.Currency != "EUR" || withCurrency.CostCenter != "GENERAL" {
		t.Fatalf("upcasted non-blank currency event = %+v, want currency EUR and cost_center GENERAL", withCurrency)
	}

	spec := payoutSpec(t)
	spec.Given(legacy).
		When("payout-exp-1", validQueueCommand(), domain.DecideQueuePayout).
		ThenNoEvents().
		ThenState(func(state domain.Payout) {
			if state.Currency != "USD" || state.CostCenter != "GENERAL" || state.Status != domain.StatusQueued {
				t.Fatalf("unexpected state after v1 upcast: %+v", state)
			}
		})
}

// Rule 8: FailPayout validation, idempotency, and terminal guards.
func TestPayoutRule08_FailPayoutValidationAndTerminal(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)
	queued := queuedEvent()
	settled := eventsv1.PayoutSettled{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", BankReference: "bank-ref-1", WebhookID: "wh-1",
	}
	failed := eventsv1.PayoutFailed{PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "bank refusal"}

	spec.When("payout-exp-1", domain.FailPayout{PayoutID: "payout-exp-1", Reason: "x"}, domain.DecideFailPayout).
		ThenErrorIs(domain.ErrPayoutNotFound)

	spec.Given(queued).
		When("payout-exp-1", domain.FailPayout{PayoutID: "payout-exp-1", Reason: ""}, domain.DecideFailPayout).
		ThenErrorIs(domain.ErrInvalidFailureReason)

	spec.Given(queued).
		When("payout-exp-1", domain.FailPayout{PayoutID: "payout-exp-1", Reason: "bank refusal"}, domain.DecideFailPayout).
		Then(failed)

	spec.Given(queued, failed).
		When("payout-exp-1", domain.FailPayout{PayoutID: "payout-exp-1", Reason: "bank refusal"}, domain.DecideFailPayout).
		ThenNoEvents()

	spec.Given(queued, failed).
		When("payout-exp-1", domain.FailPayout{PayoutID: "payout-exp-1", Reason: "other"}, domain.DecideFailPayout).
		ThenErrorIs(domain.ErrPayoutAlreadyTerminal)

	spec.Given(queued, settled).
		When("payout-exp-1", domain.FailPayout{PayoutID: "payout-exp-1", Reason: "bank refusal"}, domain.DecideFailPayout).
		ThenErrorIs(domain.ErrPayoutAlreadyTerminal)
}

// Rule 10: RecordBankWebhook validates existence, webhook_id, status, and required references/reasons.
func TestPayoutRule10_RecordBankWebhookValidation(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)

	spec.When("payout-exp-1", domain.RecordBankWebhook{PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "settled", BankReference: "ref"},
		domain.DecideRecordBankWebhook).ThenErrorIs(domain.ErrPayoutNotFound)

	spec.Given(queuedEvent()).
		When("payout-exp-1", domain.RecordBankWebhook{PayoutID: "payout-exp-1", WebhookID: "", Status: "settled", BankReference: "ref"},
			domain.DecideRecordBankWebhook).
		ThenErrorIs(domain.ErrInvalidWebhook)

	for _, cmd := range []domain.RecordBankWebhook{
		{PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "unknown"},
		{PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "settled"},
		{PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "deferred"},
		{PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "failed"},
	} {
		spec.Given(queuedEvent()).When("payout-exp-1", cmd, domain.DecideRecordBankWebhook).
			ThenErrorIs(domain.ErrInvalidWebhook)
	}

	spec.Given(queuedEvent()).
		When("payout-exp-1", domain.RecordBankWebhook{PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "settled", BankReference: "ref-1"},
			domain.DecideRecordBankWebhook).
		Then(eventsv1.PayoutSettled{PayoutID: "payout-exp-1", ExpenseID: "exp-1", BankReference: "ref-1", WebhookID: "wh-1"})

	spec.Given(queuedEvent()).
		When("payout-exp-1", domain.RecordBankWebhook{PayoutID: "payout-exp-1", WebhookID: "wh-2", Status: "deferred", Reason: "cutoff"},
			domain.DecideRecordBankWebhook).
		Then(eventsv1.PayoutDeferred{PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "cutoff", WebhookID: "wh-2"})

	spec.Given(queuedEvent()).
		When("payout-exp-1", domain.RecordBankWebhook{PayoutID: "payout-exp-1", WebhookID: "wh-3", Status: "failed", Reason: "account closed"},
			domain.DecideRecordBankWebhook).
		Then(eventsv1.PayoutFailed{PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "account closed"})
}

// Rule 11: duplicate webhook_id for settled/deferred is a no-op; a new webhook after settlement is rejected.
func TestPayoutRule11_RecordBankWebhookIdempotencyAndSettled(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)
	settled := eventsv1.PayoutSettled{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", BankReference: "ref-1", WebhookID: "wh-1",
	}
	deferred := eventsv1.PayoutDeferred{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "cutoff", WebhookID: "wh-d",
	}

	spec.Given(queuedEvent(), settled).
		When("payout-exp-1", domain.RecordBankWebhook{
			PayoutID: "payout-exp-1", WebhookID: "wh-1", Status: "settled", BankReference: "ref-1",
		}, domain.DecideRecordBankWebhook).
		ThenNoEvents()

	spec.Given(queuedEvent(), settled).
		When("payout-exp-1", domain.RecordBankWebhook{
			PayoutID: "payout-exp-1", WebhookID: "wh-2", Status: "settled", BankReference: "ref-2",
		}, domain.DecideRecordBankWebhook).
		ThenErrorIs(domain.ErrPayoutAlreadySettled)

	spec.Given(queuedEvent(), deferred).
		When("payout-exp-1", domain.RecordBankWebhook{
			PayoutID: "payout-exp-1", WebhookID: "wh-d", Status: "deferred", Reason: "cutoff",
		}, domain.DecideRecordBankWebhook).
		ThenNoEvents()
}

// Rule 12: PayoutRecoveryPolicy translates a deferred payout into an automatic retry command.
func TestPayoutRule12_PayoutRecoveryPolicyRequestedBy(t *testing.T) {
	t.Parallel()
	cmd := domain.PayoutRecoveryPolicy("payout-exp-1")
	if cmd.PayoutID != "payout-exp-1" || cmd.RequestedBy != "policy:payout-recovery" {
		t.Fatalf("unexpected recovery command: %+v", cmd)
	}
}

// Rule 13: RetryPayout preserves the actor-supplied requested_by value (FinanceOps HTTP path).
func TestPayoutRule13_RetryPayoutPreservesRequestedBy(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)
	failed := eventsv1.PayoutFailed{PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "bank refusal"}

	spec.Given(queuedEvent(), failed).
		When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"},
			domain.DecideRetryPayout).
		ThenState(func(state domain.Payout) {
			if state.RequestedBy != "finance-ops:fin-7" || state.AttemptCount != 2 || state.Status != domain.StatusQueued ||
				state.CostCenter != "GENERAL" {
				t.Fatalf("unexpected retried state: %+v", state)
			}
		})
}

// Rule 14: RetryPayout requires FAILED/DEFERRED status and attempt_count strictly below 3.
func TestPayoutRule14_RetryPayoutGuardsAndAttemptCap(t *testing.T) {
	t.Parallel()
	spec := payoutSpec(t)
	failed := eventsv1.PayoutFailed{PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "bank refusal"}
	deferred := eventsv1.PayoutDeferred{PayoutID: "payout-exp-1", ExpenseID: "exp-1", Reason: "cutoff", WebhookID: "wh-d"}
	settled := eventsv1.PayoutSettled{PayoutID: "payout-exp-1", ExpenseID: "exp-1", BankReference: "ref", WebhookID: "wh-s"}

	spec.When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"},
		domain.DecideRetryPayout).ThenErrorIs(domain.ErrPayoutNotFound)

	spec.Given(queuedEvent()).
		When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"}, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrPayoutNotRetryable)

	spec.Given(queuedEvent(), settled).
		When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"}, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrPayoutNotRetryable)

	if domain.MaxAttempts != 3 {
		t.Fatalf("domain.MaxAttempts = %d, want 3", domain.MaxAttempts)
	}
	if domain.SnapshotEvery != 5 {
		t.Fatalf("domain.SnapshotEvery = %d, want 5", domain.SnapshotEvery)
	}

	retriedOnce := eventsv1.PayoutRetried{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", AttemptCount: 2, RequestedBy: "finance-ops:fin-7",
	}
	retriedTwice := eventsv1.PayoutRetried{
		PayoutID: "payout-exp-1", ExpenseID: "exp-1", AttemptCount: 3, RequestedBy: "policy:payout-recovery",
	}

	spec.Given(queuedEvent(), failed, retriedOnce, failed).
		When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"}, domain.DecideRetryPayout).
		Then(eventsv1.PayoutRetried{
			PayoutID: "payout-exp-1", ExpenseID: "exp-1", AttemptCount: 3, RequestedBy: "finance-ops:fin-7",
		})

	spec.Given(queuedEvent(), deferred, retriedOnce, deferred, retriedTwice, failed).
		When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"}, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrMaxRetryAttemptsExceeded)

	spec.Given(queuedEvent(), deferred).
		When("payout-exp-1", domain.RetryPayout{PayoutID: "payout-exp-1", RequestedBy: "finance-ops:fin-7"}, domain.DecideRetryPayout).
		Then(eventsv1.PayoutRetried{
			PayoutID: "payout-exp-1", ExpenseID: "exp-1", AttemptCount: 2, RequestedBy: "finance-ops:fin-7",
		})
}
