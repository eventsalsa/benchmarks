package domain

import (
	"strings"
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
)

func TestMarkPayoutFailedRule9NotFound(t *testing.T) {
	spec := reimbursementSpec(t)
	cmd := MarkPayoutFailed{
		ReimbursementID: "exp-1", FailureReason: "declined",
		FailedAt: time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC),
	}
	spec.When("exp-1", cmd, DecideMarkPayoutFailed).ThenErrorIs(ErrPayoutNotFound)
}

func TestMarkPayoutFailedRule10FailureReason(t *testing.T) {
	spec := reimbursementSpec(t)
	given := spec.Given(requestedEvent("exp-1"))
	failedAt := time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC)

	blank := MarkPayoutFailed{ReimbursementID: "exp-1", FailureReason: "\t \n", FailedAt: failedAt}
	given.When("exp-1", blank, DecideMarkPayoutFailed).ThenErrorIs(ErrEmptyFailureReason)

	exact200 := MarkPayoutFailed{ReimbursementID: "exp-1", FailureReason: strings.Repeat("r", 200), FailedAt: failedAt}
	given.When("exp-1", exact200, DecideMarkPayoutFailed).Then(v1.PayoutFailed{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", FailureReason: exact200.FailureReason, FailedAt: failedAt,
	})

	over200 := MarkPayoutFailed{ReimbursementID: "exp-1", FailureReason: strings.Repeat("r", 201), FailedAt: failedAt}
	given.When("exp-1", over200, DecideMarkPayoutFailed).ThenErrorIs(ErrEmptyFailureReason)

	trimmed := MarkPayoutFailed{ReimbursementID: "exp-1", FailureReason: "  declined  ", FailedAt: failedAt}
	given.When("exp-1", trimmed, DecideMarkPayoutFailed).Then(v1.PayoutFailed{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", FailureReason: "declined", FailedAt: failedAt,
	})
}

func TestMarkPayoutFailedRule11Idempotent(t *testing.T) {
	spec := reimbursementSpec(t)
	failedAt := time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC)
	given := spec.Given(
		requestedEvent("exp-1"),
		v1.PayoutFailed{ReimbursementID: "exp-1", ExpenseID: "exp-1", FailureReason: "declined", FailedAt: failedAt},
	)
	cmd := MarkPayoutFailed{ReimbursementID: "exp-1", FailureReason: "declined again", FailedAt: failedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideMarkPayoutFailed).ThenNoEvents()
}

func TestMarkPayoutFailedRule12AlreadySucceeded(t *testing.T) {
	spec := reimbursementSpec(t)
	settledAt := time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC)
	given := spec.Given(
		requestedEvent("exp-1"),
		v1.PayoutSucceeded{ReimbursementID: "exp-1", ExpenseID: "exp-1", BankReference: "bank-1", SettledAt: settledAt},
	)
	cmd := MarkPayoutFailed{ReimbursementID: "exp-1", FailureReason: "declined", FailedAt: settledAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideMarkPayoutFailed).ThenErrorIs(ErrPayoutAlreadySucceeded)
}
