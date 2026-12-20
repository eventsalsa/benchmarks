package domain

import (
	"strings"
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
)

func TestMarkPayoutSucceededRule5NotFound(t *testing.T) {
	spec := reimbursementSpec(t)
	cmd := MarkPayoutSucceeded{
		ReimbursementID: "exp-1", BankReference: "bank-1",
		SettledAt: time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC),
	}
	spec.When("exp-1", cmd, DecideMarkPayoutSucceeded).ThenErrorIs(ErrPayoutNotFound)
}

func TestMarkPayoutSucceededRule6BankReference(t *testing.T) {
	spec := reimbursementSpec(t)
	given := spec.Given(requestedEvent("exp-1"))
	settledAt := time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC)

	blank := MarkPayoutSucceeded{ReimbursementID: "exp-1", BankReference: "   ", SettledAt: settledAt}
	given.When("exp-1", blank, DecideMarkPayoutSucceeded).ThenErrorIs(ErrEmptyBankReference)

	exact120 := MarkPayoutSucceeded{ReimbursementID: "exp-1", BankReference: strings.Repeat("b", 120), SettledAt: settledAt}
	given.When("exp-1", exact120, DecideMarkPayoutSucceeded).Then(v1.PayoutSucceeded{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", BankReference: exact120.BankReference, SettledAt: settledAt,
	})

	over120 := MarkPayoutSucceeded{ReimbursementID: "exp-1", BankReference: strings.Repeat("b", 121), SettledAt: settledAt}
	given.When("exp-1", over120, DecideMarkPayoutSucceeded).ThenErrorIs(ErrEmptyBankReference)

	trimmed := MarkPayoutSucceeded{ReimbursementID: "exp-1", BankReference: "  bank-ref  ", SettledAt: settledAt}
	given.When("exp-1", trimmed, DecideMarkPayoutSucceeded).Then(v1.PayoutSucceeded{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", BankReference: "bank-ref", SettledAt: settledAt,
	})
}

func TestMarkPayoutSucceededRule7Idempotent(t *testing.T) {
	spec := reimbursementSpec(t)
	settledAt := time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC)
	given := spec.Given(
		requestedEvent("exp-1"),
		v1.PayoutSucceeded{ReimbursementID: "exp-1", ExpenseID: "exp-1", BankReference: "bank-1", SettledAt: settledAt},
	)
	cmd := MarkPayoutSucceeded{ReimbursementID: "exp-1", BankReference: "bank-2", SettledAt: settledAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideMarkPayoutSucceeded).ThenNoEvents()
}

func TestMarkPayoutSucceededRule8AlreadyFailed(t *testing.T) {
	spec := reimbursementSpec(t)
	failedAt := time.Date(2026, 1, 3, 4, 0, 0, 0, time.UTC)
	given := spec.Given(
		requestedEvent("exp-1"),
		v1.PayoutFailed{ReimbursementID: "exp-1", ExpenseID: "exp-1", FailureReason: "declined", FailedAt: failedAt},
	)
	cmd := MarkPayoutSucceeded{ReimbursementID: "exp-1", BankReference: "bank-1", SettledAt: failedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideMarkPayoutSucceeded).ThenErrorIs(ErrPayoutAlreadyFailed)
}
