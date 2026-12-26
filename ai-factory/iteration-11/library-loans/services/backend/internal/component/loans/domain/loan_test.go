package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
)

func TestLoanCheckoutAndReturn(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	due := now.Add(domain.DefaultLoanDuration)

	checkedOut := eventsv1.CopyCheckedOut{
		LoanID:       "l-1",
		PatronID:     "p-1",
		CopyID:       "c-1",
		CheckedOutAt: now,
		DueAt:        due,
	}

	t.Run("checkout succeeds", func(t *testing.T) {
		spectest.For(t, domain.InitialLoan, domain.EvolveLoan).
			Given().
			When("l-1", struct{}{}, func(s domain.Loan, _ struct{}) ([]domain.Event, error) {
				return domain.Checkout(s, "p-1", "c-1", "active", "available", 0, now)
			}).
			Then(checkedOut)
	})

	t.Run("checkout suspended patron rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialLoan, domain.EvolveLoan).
			Given().
			When("l-1", struct{}{}, func(s domain.Loan, _ struct{}) ([]domain.Event, error) {
				return domain.Checkout(s, "p-1", "c-1", "suspended", "available", 0, now)
			}).
			ThenErrorIs(domain.ErrPatronNotEligible)
	})

	t.Run("checkout quarantined copy rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialLoan, domain.EvolveLoan).
			Given().
			When("l-1", struct{}{}, func(s domain.Loan, _ struct{}) ([]domain.Event, error) {
				return domain.Checkout(s, "p-1", "c-1", "active", "quarantined", 0, now)
			}).
			ThenErrorIs(domain.ErrCopyNotAvailable)
	})

	t.Run("checkout max loans reached rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialLoan, domain.EvolveLoan).
			Given().
			When("l-1", struct{}{}, func(s domain.Loan, _ struct{}) ([]domain.Event, error) {
				return domain.Checkout(s, "p-1", "c-1", "active", "available", domain.MaxActiveLoans, now)
			}).
			ThenErrorIs(domain.ErrMaxActiveLoansReached)
	})

	t.Run("return damaged and overdue emits both events", func(t *testing.T) {
		returnedAt := due.Add(26 * time.Hour) // ceil(26/24) = 2 days -> 200 cents
		spectest.For(t, domain.InitialLoan, domain.EvolveLoan).
			Given(checkedOut).
			When("l-1", struct{}{}, func(s domain.Loan, _ struct{}) ([]domain.Event, error) {
				return domain.Return(s, domain.ConditionDamaged, returnedAt)
			}).
			Then(
				eventsv1.CopyReturnedDamaged{
					LoanID:     "l-1",
					PatronID:   "p-1",
					CopyID:     "c-1",
					ReturnedAt: returnedAt,
				},
				eventsv1.LoanLateFeeIncurred{
					LoanID:      "l-1",
					PatronID:    "p-1",
					CopyID:      "c-1",
					DaysOverdue: 2,
					AmountCents: 200,
					Currency:    "USD",
					AssessedAt:  returnedAt,
				},
			)
	})

	t.Run("return already returned rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialLoan, domain.EvolveLoan).
			Given(checkedOut, eventsv1.CopyReturnedIntact{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", ReturnedAt: now,
			}).
			When("l-1", struct{}{}, func(s domain.Loan, _ struct{}) ([]domain.Event, error) {
				return domain.Return(s, domain.ConditionIntact, now)
			}).
			ThenErrorIs(domain.ErrLoanAlreadyReturned)
	})
}
