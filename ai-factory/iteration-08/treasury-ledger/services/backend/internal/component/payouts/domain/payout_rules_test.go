package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"treasury-ledger/backend/internal/component/payouts/domain"
	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
)

const (
	testExpenseID   = "exp-1"
	testPayoutID    = "payout-exp-1"
	testRecipientID = "emp-1"
	testQueuedAt    = "2026-01-01T00:00:00Z"
	testPreparedAt  = "2026-01-01T01:00:00Z"
	testOccurredAt  = "2026-01-01T02:00:00Z"
	testRetriedAt   = "2026-01-01T03:00:00Z"
	testAuditID     = "audit-payout-exp-1"
)

func newPayoutSpec(t *testing.T) *spectest.Spec[domain.Payout, any] {
	t.Helper()
	return spectest.For(t, domain.InitialPayout, domain.EvolvePayout)
}

func newAuditSpec(t *testing.T) *spectest.Spec[domain.PayoutAudit, any] {
	t.Helper()
	return spectest.For(t, domain.InitialPayoutAudit, domain.EvolvePayoutAudit)
}

func baseQueueCmd() domain.QueuePayout {
	return domain.QueuePayout{
		PayoutID:    testPayoutID,
		ExpenseID:   testExpenseID,
		RecipientID: testRecipientID,
		AmountCents: 5000,
		QueuedAt:    testQueuedAt,
	}
}

func queuedEvent(cmd domain.QueuePayout) eventsv2.PayoutQueued {
	return eventsv2.PayoutQueued{
		PayoutID:    cmd.PayoutID,
		ExpenseID:   cmd.ExpenseID,
		RecipientID: cmd.RecipientID,
		AmountCents: cmd.AmountCents,
		Currency:    eventsv2.DefaultCurrency,
		CostCenter:  eventsv2.DefaultCostCenter,
		QueuedAt:    cmd.QueuedAt,
	}
}

func preparedEventFromQueue(cmd domain.QueuePayout) eventsv1.PayoutSubmissionPrepared {
	return eventsv1.PayoutSubmissionPrepared{
		PayoutID:       cmd.PayoutID,
		IdempotencyKey: cmd.PayoutID,
		AmountCents:    cmd.AmountCents,
		PreparedAt:     testPreparedAt,
	}
}

func submittedEvent() eventsv1.PayoutSubmitted {
	return eventsv1.PayoutSubmitted{
		PayoutID:    testPayoutID,
		ExternalRef: "bank-ref-1",
		SubmittedAt: testOccurredAt,
	}
}

func failedEvent(code, reason string) eventsv1.PayoutFailed {
	return eventsv1.PayoutFailed{
		PayoutID:    testPayoutID,
		FailureCode: code,
		Reason:      reason,
		FailedAt:    testOccurredAt,
	}
}

func settledEvent() eventsv1.PayoutSettled {
	return eventsv1.PayoutSettled{
		PayoutID:    testPayoutID,
		ExternalRef: "bank-ref-1",
		SettledAt:   testOccurredAt,
	}
}

func retriedEvent(count int64) eventsv1.PayoutRetried {
	return eventsv1.PayoutRetried{
		PayoutID:    testPayoutID,
		RetryCount:  count,
		RequestedBy: domain.PayoutRetryPolicyActor,
		RetriedAt:   testRetriedAt,
	}
}

// Rule 1: QueuePayout requires deterministic payout-<expense_id> and valid non-blank fields/amount.
func TestRule01QueuePayoutValidation(t *testing.T) {
	t.Parallel()

	if got := domain.PayoutIDFor(testExpenseID); got != testPayoutID {
		t.Fatalf("PayoutIDFor(%q) = %q, want %q", testExpenseID, got, testPayoutID)
	}

	valid := baseQueueCmd()
	cases := []struct {
		mutate  func(*domain.QueuePayout)
		name    string
		wantErr error
	}{
		{name: "valid", mutate: func(*domain.QueuePayout) {}},
		{name: "blank payout id", mutate: func(c *domain.QueuePayout) { c.PayoutID = " " }, wantErr: domain.ErrInvalidPayout},
		{name: "blank expense id", mutate: func(c *domain.QueuePayout) { c.ExpenseID = "" }, wantErr: domain.ErrInvalidPayout},
		{name: "blank recipient", mutate: func(c *domain.QueuePayout) { c.RecipientID = "  " }, wantErr: domain.ErrInvalidPayout},
		{name: "zero amount", mutate: func(c *domain.QueuePayout) { c.AmountCents = 0 }, wantErr: domain.ErrInvalidPayout},
		{name: "negative amount", mutate: func(c *domain.QueuePayout) { c.AmountCents = -1 }, wantErr: domain.ErrInvalidPayout},
		{name: "non deterministic id", mutate: func(c *domain.QueuePayout) { c.PayoutID = "payout-other" }, wantErr: domain.ErrInvalidPayout},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmd := valid
			tc.mutate(&cmd)
			spec := newPayoutSpec(t)
			outcome := spec.When(testPayoutID, cmd, domain.DecideQueuePayout)
			if tc.wantErr != nil {
				outcome.ThenErrorIs(tc.wantErr)
				return
			}
			outcome.Then(queuedEvent(cmd))
		})
	}
}

// Rule 2: QueuePayout is idempotent for matching payloads and rejects mismatches with ErrPayoutConflict.
func TestRule02QueuePayoutIdempotency(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	given := queuedEvent(original)
	spec := newPayoutSpec(t)

	spec.Given(given).
		When(testPayoutID, original, domain.DecideQueuePayout).
		ThenNoEvents()

	differentRecipient := original
	differentRecipient.RecipientID = "emp-2"
	spec.Given(given).
		When(testPayoutID, differentRecipient, domain.DecideQueuePayout).
		ThenErrorIs(domain.ErrPayoutConflict)

	differentAmount := original
	differentAmount.AmountCents = original.AmountCents + 100
	spec.Given(given).
		When(testPayoutID, differentAmount, domain.DecideQueuePayout).
		ThenErrorIs(domain.ErrPayoutConflict)
}

// Rule 3: PayoutDispatchPolicy derives independent PrepareBankSubmission and RecordPayoutAudit commands.
func TestRule03PayoutDispatchPolicy(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	queued := queuedEvent(original)
	prepare, audit := (domain.PayoutDispatchPolicy{}).OnPayoutQueued(queued)

	if prepare.PayoutID != testPayoutID || prepare.PreparedAt != testQueuedAt {
		t.Fatalf("unexpected prepare command: %+v", prepare)
	}
	if audit.AuditID != domain.AuditIDFor(testPayoutID) ||
		audit.PayoutID != testPayoutID ||
		audit.ExpenseID != testExpenseID ||
		audit.AmountCents != original.AmountCents ||
		audit.RecordedAt != testQueuedAt {
		t.Fatalf("unexpected audit command: %+v", audit)
	}

	spec := newPayoutSpec(t)
	spec.Given(queued).
		When(testPayoutID, prepare, domain.DecidePrepareBankSubmission).
		Then(eventsv1.PayoutSubmissionPrepared{
			PayoutID:       testPayoutID,
			IdempotencyKey: testPayoutID,
			AmountCents:    original.AmountCents,
			PreparedAt:     testQueuedAt,
		})

	auditSpec := newAuditSpec(t)
	auditSpec.When(audit.AuditID, audit, domain.DecideRecordPayoutAudit).
		Then(eventsv1.PayoutAuditRecorded{
			AuditID:     domain.AuditIDFor(testPayoutID),
			PayoutID:    testPayoutID,
			ExpenseID:   testExpenseID,
			AmountCents: original.AmountCents,
			RecordedAt:  testQueuedAt,
		})
}

// Rule 4: PrepareBankSubmission prepares queued/retrying payouts and no-ops for later states.
func TestRule04PrepareBankSubmission(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	queued := queuedEvent(original)
	prepared := eventsv1.PayoutSubmissionPrepared{
		PayoutID:       testPayoutID,
		IdempotencyKey: testPayoutID,
		AmountCents:    original.AmountCents,
		PreparedAt:     testPreparedAt,
	}
	prepare := domain.PrepareBankSubmission{PayoutID: testPayoutID, PreparedAt: testPreparedAt}

	spec := newPayoutSpec(t)
	spec.When(testPayoutID, prepare, domain.DecidePrepareBankSubmission).
		ThenErrorIs(domain.ErrPayoutNotFound)

	spec.Given(queued).
		When(testPayoutID, prepare, domain.DecidePrepareBankSubmission).
		Then(prepared)

	spec.Given(queued, failedEvent("bank_rejected", "account closed"), retriedEvent(1)).
		When(testPayoutID, prepare, domain.DecidePrepareBankSubmission).
		Then(prepared)

	noopStates := []struct {
		name   string
		events []any
	}{
		{name: "already prepared", events: []any{queued, prepared}},
		{name: "already submitted", events: []any{queued, prepared, submittedEvent()}},
		{name: "already settled", events: []any{queued, prepared, submittedEvent(), settledEvent()}},
		{name: "already failed", events: []any{queued, prepared, failedEvent("bank_rejected", "account closed")}},
	}
	for _, tc := range noopStates {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			subSpec := newPayoutSpec(t)
			subSpec.Given(tc.events...).
				When(testPayoutID, prepare, domain.DecidePrepareBankSubmission).
				ThenNoEvents()
		})
	}
}

// Rule 5: RecordPayoutAudit derives audit-<payout_id> and no-ops when already recorded.
func TestRule05RecordPayoutAudit(t *testing.T) {
	t.Parallel()

	if got := domain.AuditIDFor(testPayoutID); got != testAuditID {
		t.Fatalf("AuditIDFor(%q) = %q, want %q", testPayoutID, got, testAuditID)
	}

	valid := domain.RecordPayoutAudit{
		AuditID:     testAuditID,
		PayoutID:    testPayoutID,
		ExpenseID:   testExpenseID,
		AmountCents: 5000,
		RecordedAt:  testQueuedAt,
	}
	spec := newAuditSpec(t)

	badID := valid
	badID.AuditID = "audit-other"
	spec.When(valid.AuditID, badID, domain.DecideRecordPayoutAudit).
		ThenErrorIs(domain.ErrInvalidAudit)

	blankExpense := valid
	blankExpense.ExpenseID = " "
	spec.When(valid.AuditID, blankExpense, domain.DecideRecordPayoutAudit).
		ThenErrorIs(domain.ErrInvalidAudit)

	recorded := eventsv1.PayoutAuditRecorded{
		AuditID:     valid.AuditID,
		PayoutID:    valid.PayoutID,
		ExpenseID:   valid.ExpenseID,
		AmountCents: valid.AmountCents,
		RecordedAt:  valid.RecordedAt,
	}
	spec.When(valid.AuditID, valid, domain.DecideRecordPayoutAudit).
		Then(recorded)

	spec.Given(recorded).
		When(valid.AuditID, valid, domain.DecideRecordPayoutAudit).
		ThenNoEvents()
}

// Rule 6: BankTransferPolicy maps gateway results into decisive outcome commands.
func TestRule06BankTransferPolicy(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	queued := queuedEvent(original)
	prepared := preparedEventFromQueue(original)
	policy := domain.BankTransferPolicy{}

	accepted := policy.OnBankTransferResult(prepared, domain.BankTransferOutcome{
		Status:      domain.BankTransferAccepted,
		ExternalRef: "bank-ref-1",
	}, testOccurredAt)
	if !accepted.Succeeded || accepted.ExternalRef != "bank-ref-1" || accepted.PayoutID != testPayoutID {
		t.Fatalf("unexpected accepted outcome command: %+v", accepted)
	}

	spec := newPayoutSpec(t)
	spec.Given(queued, prepared).
		When(testPayoutID, accepted, domain.DecideRecordBankSubmissionOutcome).
		Then(eventsv1.PayoutSubmitted{
			PayoutID:    testPayoutID,
			ExternalRef: "bank-ref-1",
			SubmittedAt: testOccurredAt,
		})

	rejected := policy.OnBankTransferResult(prepared, domain.BankTransferOutcome{
		Status:      domain.BankTransferRejected,
		FailureCode: "invalid_account",
		Reason:      "account closed",
	}, testOccurredAt)
	if rejected.Succeeded || rejected.FailureCode != "invalid_account" || rejected.Reason != "account closed" {
		t.Fatalf("unexpected rejected outcome command: %+v", rejected)
	}

	spec.Given(queued, prepared).
		When(testPayoutID, rejected, domain.DecideRecordBankSubmissionOutcome).
		Then(eventsv1.PayoutFailed{
			PayoutID:    testPayoutID,
			FailureCode: "invalid_account",
			Reason:      "account closed",
			FailedAt:    testOccurredAt,
		})
}

// Rule 7: RecordBankSubmissionOutcome requires prepared state with idempotent outcome handling.
func TestRule07RecordBankSubmissionOutcome(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	queued := queuedEvent(original)
	prepared := preparedEventFromQueue(original)

	success := domain.RecordBankSubmissionOutcome{
		PayoutID:    testPayoutID,
		Succeeded:   true,
		ExternalRef: "bank-ref-1",
		OccurredAt:  testOccurredAt,
	}
	failure := domain.RecordBankSubmissionOutcome{
		PayoutID:    testPayoutID,
		Succeeded:   false,
		FailureCode: "invalid_account",
		Reason:      "account closed",
		OccurredAt:  testOccurredAt,
	}

	spec := newPayoutSpec(t)
	spec.When(testPayoutID, success, domain.DecideRecordBankSubmissionOutcome).
		ThenErrorIs(domain.ErrPayoutNotFound)
	spec.Given(queued).
		When(testPayoutID, success, domain.DecideRecordBankSubmissionOutcome).
		ThenErrorIs(domain.ErrInvalidState)
	spec.Given(queued).
		When(testPayoutID, failure, domain.DecideRecordBankSubmissionOutcome).
		ThenErrorIs(domain.ErrInvalidState)

	spec.Given(queued, prepared).
		When(testPayoutID, failure, domain.DecideRecordBankSubmissionOutcome).
		Then(eventsv1.PayoutFailed{
			PayoutID:    testPayoutID,
			FailureCode: failure.FailureCode,
			Reason:      failure.Reason,
			FailedAt:    failure.OccurredAt,
		})

	spec.Given(queued, prepared, submittedEvent()).
		When(testPayoutID, success, domain.DecideRecordBankSubmissionOutcome).
		ThenNoEvents()
	spec.Given(queued, prepared, submittedEvent(), settledEvent()).
		When(testPayoutID, success, domain.DecideRecordBankSubmissionOutcome).
		ThenNoEvents()

	failed := failedEvent(failure.FailureCode, failure.Reason)
	spec.Given(queued, prepared, failed).
		When(testPayoutID, failure, domain.DecideRecordBankSubmissionOutcome).
		ThenNoEvents()

	mismatchedFailure := failure
	mismatchedFailure.Reason = "different reason"
	spec.Given(queued, prepared, failed).
		When(testPayoutID, mismatchedFailure, domain.DecideRecordBankSubmissionOutcome).
		ThenErrorIs(domain.ErrInvalidState)

	spec.Given(queued, prepared, failed).
		When(testPayoutID, success, domain.DecideRecordBankSubmissionOutcome).
		ThenErrorIs(domain.ErrInvalidState)
}

// Rule 8: RecordBankWebhook processes settled/failed callbacks idempotently and rejects invalid status/conflicts.
func TestRule08RecordBankWebhook(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	queued := queuedEvent(original)
	prepared := preparedEventFromQueue(original)
	submitted := submittedEvent()

	settledCmd := domain.RecordBankWebhook{
		PayoutID:    testPayoutID,
		ExternalRef: "bank-ref-1",
		Status:      "settled",
		OccurredAt:  testOccurredAt,
	}
	failedCmd := domain.RecordBankWebhook{
		PayoutID:    testPayoutID,
		FailureCode: "bank_rejected",
		Reason:      "routing failure",
		Status:      "failed",
		OccurredAt:  testOccurredAt,
	}

	spec := newPayoutSpec(t)
	spec.When(testPayoutID, settledCmd, domain.DecideRecordBankWebhook).
		ThenErrorIs(domain.ErrPayoutNotFound)

	spec.Given(queued, prepared, submitted).
		When(testPayoutID, settledCmd, domain.DecideRecordBankWebhook).
		Then(settledEvent())

	spec.Given(queued, prepared, submitted, settledEvent()).
		When(testPayoutID, settledCmd, domain.DecideRecordBankWebhook).
		ThenNoEvents()

	spec.Given(queued, prepared, submitted).
		When(testPayoutID, failedCmd, domain.DecideRecordBankWebhook).
		Then(eventsv1.PayoutFailed{
			PayoutID:    testPayoutID,
			FailureCode: failedCmd.FailureCode,
			Reason:      failedCmd.Reason,
			FailedAt:    failedCmd.OccurredAt,
		})

	failed := failedEvent(failedCmd.FailureCode, failedCmd.Reason)
	spec.Given(queued, prepared, failed).
		When(testPayoutID, failedCmd, domain.DecideRecordBankWebhook).
		ThenNoEvents()

	unknown := settledCmd
	unknown.Status = "processing"
	spec.Given(queued, prepared, submitted).
		When(testPayoutID, unknown, domain.DecideRecordBankWebhook).
		ThenErrorIs(domain.ErrInvalidWebhook)

	conflictingFailure := failedCmd
	conflictingFailure.OccurredAt = "2026-01-01T04:00:00Z"
	spec.Given(queued, prepared, submitted, settledEvent()).
		When(testPayoutID, conflictingFailure, domain.DecideRecordBankWebhook).
		ThenErrorIs(domain.ErrInvalidState)
}

// Rule 9: RetryPayout works for FinanceOps and PayoutRetryPolicy, permits < 3 prior retries, and increments count.
func TestRule09RetryPayout(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	queued := queuedEvent(original)
	prepared := preparedEventFromQueue(original)
	failed := failedEvent("bank_rejected", "account closed")

	financeOpsRetry := domain.RetryPayout{
		PayoutID:    testPayoutID,
		RequestedBy: "finance-1",
		RetriedAt:   testRetriedAt,
	}
	policyCmd := (domain.PayoutRetryPolicy{}).OnPayoutFailed(failed, testRetriedAt)
	if policyCmd.RequestedBy != domain.PayoutRetryPolicyActor {
		t.Fatalf("policy requested_by = %q, want %q", policyCmd.RequestedBy, domain.PayoutRetryPolicyActor)
	}

	spec := newPayoutSpec(t)
	blankActor := financeOpsRetry
	blankActor.RequestedBy = " "
	spec.Given(queued, prepared, failed).
		When(testPayoutID, blankActor, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrInvalidPayout)

	spec.When(testPayoutID, financeOpsRetry, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrPayoutNotFound)

	for _, tc := range []struct {
		events []any
		name   string
	}{
		{name: "queued", events: []any{queued}},
		{name: "submitted", events: []any{queued, prepared, submittedEvent()}},
		{name: "settled", events: []any{queued, prepared, submittedEvent(), settledEvent()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			subSpec := newPayoutSpec(t)
			subSpec.Given(tc.events...).
				When(testPayoutID, financeOpsRetry, domain.DecideRetryPayout).
				ThenErrorIs(domain.ErrPayoutNotRetryable)
		})
	}

	spec.Given(queued, prepared, failed).
		When(testPayoutID, financeOpsRetry, domain.DecideRetryPayout).
		Then(eventsv1.PayoutRetried{
			PayoutID:    testPayoutID,
			RetryCount:  1,
			RequestedBy: financeOpsRetry.RequestedBy,
			RetriedAt:   financeOpsRetry.RetriedAt,
		})

	spec.Given(queued, prepared, failed).
		When(testPayoutID, policyCmd, domain.DecideRetryPayout).
		Then(eventsv1.PayoutRetried{
			PayoutID:    testPayoutID,
			RetryCount:  1,
			RequestedBy: domain.PayoutRetryPolicyActor,
			RetriedAt:   testRetriedAt,
		})

	spec.Given(queued, prepared, failed, retriedEvent(1)).
		When(testPayoutID, financeOpsRetry, domain.DecideRetryPayout).
		ThenState(func(state domain.Payout) {
			if state.Status != domain.PayoutStatusRetrying || state.RetryCount != 2 {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(queued, prepared, failed, retriedEvent(1), retriedEvent(2)).
		When(testPayoutID, financeOpsRetry, domain.DecideRetryPayout).
		Then(eventsv1.PayoutRetried{
			PayoutID:    testPayoutID,
			RetryCount:  3,
			RequestedBy: financeOpsRetry.RequestedBy,
			RetriedAt:   financeOpsRetry.RetriedAt,
		})

	spec.Given(queued, prepared, failed, retriedEvent(1), retriedEvent(2), retriedEvent(3)).
		When(testPayoutID, financeOpsRetry, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrRetryLimitExceeded)

	spec.Given(queued, prepared, failed, retriedEvent(1), retriedEvent(2), retriedEvent(3)).
		When(testPayoutID, policyCmd, domain.DecideRetryPayout).
		ThenErrorIs(domain.ErrRetryLimitExceeded)
}

// Rule 10: folding committed Payout/PayoutAudit events preserves aggregate state (snapshot cadence verified in persistence tests).
func TestRule10PayoutSnapshotCadence(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	spec := newPayoutSpec(t)
	spec.Given(
		queuedEvent(original),
		preparedEventFromQueue(original),
		failedEvent("bank_rejected", "account closed"),
		retriedEvent(1),
		retriedEvent(2),
	).When(testPayoutID, domain.RetryPayout{
		PayoutID:    testPayoutID,
		RequestedBy: "finance-1",
		RetriedAt:   testRetriedAt,
	}, domain.DecideRetryPayout).
		ThenState(func(state domain.Payout) {
			if state.Status != domain.PayoutStatusRetrying || state.RetryCount != 3 {
				t.Fatalf("unexpected payout state: %+v", state)
			}
		})

	auditSpec := newAuditSpec(t)
	auditCmd := domain.RecordPayoutAudit{
		AuditID:     testAuditID,
		PayoutID:    testPayoutID,
		ExpenseID:   testExpenseID,
		AmountCents: original.AmountCents,
		RecordedAt:  testQueuedAt,
	}
	auditSpec.When(testAuditID, auditCmd, domain.DecideRecordPayoutAudit).
		ThenState(func(state domain.PayoutAudit) {
			if !state.Recorded || state.PayoutID != testPayoutID {
				t.Fatalf("unexpected audit state: %+v", state)
			}
		})
}

// Rule 11: payout ledger events fold into the expected read-model state (async TxProjection verified in projection tests).
func TestRule11PayoutLedgerReadModelState(t *testing.T) {
	t.Parallel()

	original := baseQueueCmd()
	spec := newPayoutSpec(t)
	spec.Given(
		queuedEvent(original),
		preparedEventFromQueue(original),
		submittedEvent(),
		settledEvent(),
	).When(testPayoutID, domain.RecordBankWebhook{
		PayoutID:    testPayoutID,
		ExternalRef: "bank-ref-1",
		Status:      "settled",
		OccurredAt:  testOccurredAt,
	}, domain.DecideRecordBankWebhook).
		ThenState(func(state domain.Payout) {
			if state.Status != domain.PayoutStatusSettled {
				t.Fatalf("status = %s, want settled", state.Status)
			}
			if state.ExternalRef != "bank-ref-1" {
				t.Fatalf("external_ref = %s, want bank-ref-1", state.ExternalRef)
			}
		})
}

// Rule 12: PayoutQueued v2 defaults blank currency/cost_center and upcasts historical v1 events.
func TestRule12PayoutQueuedV2DefaultsAndUpcast(t *testing.T) {
	t.Parallel()

	cmd := baseQueueCmd()
	defaulted := newPayoutSpec(t)
	defaulted.When(testPayoutID, cmd, domain.DecideQueuePayout).Then(queuedEvent(cmd))

	cmd.Currency = "EUR"
	cmd.CostCenter = "ENG"
	nonBlank := newPayoutSpec(t)
	nonBlank.When(testPayoutID, cmd, domain.DecideQueuePayout).Then(eventsv2.PayoutQueued{
		PayoutID:    testPayoutID,
		ExpenseID:   testExpenseID,
		RecipientID: testRecipientID,
		AmountCents: 5000,
		Currency:    "EUR",
		CostCenter:  "ENG",
		QueuedAt:    testQueuedAt,
	})

	historical := eventsv1.PayoutQueued{
		PayoutID:    testPayoutID,
		ExpenseID:   testExpenseID,
		RecipientID: testRecipientID,
		AmountCents: 5000,
		QueuedAt:    testQueuedAt,
	}
	upcasted, err := (eventsv2.PayoutQueued{}).UpcastFrom(historical)
	if err != nil {
		t.Fatalf("UpcastFrom: %v", err)
	}
	if upcasted.Currency != eventsv2.DefaultCurrency || upcasted.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("upcasted defaults = %q/%q, want %q/%q", upcasted.Currency, upcasted.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
	state := domain.EvolvePayout(domain.InitialPayout(testPayoutID), historical)
	if state.Currency != eventsv2.DefaultCurrency || state.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("evolved v1 state = %q/%q, want %q/%q", state.Currency, state.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
}
