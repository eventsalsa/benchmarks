package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestLoanSpec(t *testing.T) {
	checkedOut := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	due := checkedOut.Add(domain.DefaultLoanDuration)
	spec := spectest.For(t, domain.InitialLoan, domain.EvolveLoan)

	t.Run("checkout copy succeeds and validates period", func(t *testing.T) {
		spec.Given().
			When("loan-1", domain.CheckoutCopy{LoanID: "loan-1", PatronID: "p1", CopyID: "c1", CheckedOutAt: checkedOut, DueAt: due}, domain.DecideCheckoutCopy).
			Then(events.CopyCheckedOut{LoanID: "loan-1", PatronID: "p1", CopyID: "c1", CheckedOutAt: checkedOut, DueAt: due})

		spec.Given().
			When("loan-2", domain.CheckoutCopy{LoanID: "loan-2", PatronID: "p1", CopyID: "c1", CheckedOutAt: checkedOut, DueAt: checkedOut}, domain.DecideCheckoutCopy).
			ThenErrorIs(domain.ErrInvalidLoanPeriod)
	})

	t.Run("return computes overdue days ceil 24h", func(t *testing.T) {
		returned := due.Add(25 * time.Hour)
		spec.Given(events.CopyCheckedOut{
			LoanID: "loan-1", PatronID: "p1", CopyID: "c1", CheckedOutAt: checkedOut, DueAt: due,
		}).When("loan-1", domain.ReturnCopy{LoanID: "loan-1", ReturnedAt: returned, Damaged: true}, domain.DecideReturnCopy).
			Then(events.CopyReturned{
				LoanID: "loan-1", PatronID: "p1", CopyID: "c1", ReturnedAt: returned, Damaged: true, OverdueDays: 2,
			})

		spec.Given(events.CopyCheckedOut{
			LoanID: "loan-1", PatronID: "p1", CopyID: "c1", CheckedOutAt: checkedOut, DueAt: due,
		}).When("loan-1", domain.ReturnCopy{LoanID: "loan-1", ReturnedAt: due, Damaged: false}, domain.DecideReturnCopy).
			Then(events.CopyReturned{
				LoanID: "loan-1", PatronID: "p1", CopyID: "c1", ReturnedAt: due, Damaged: false, OverdueDays: 0,
			})
	})

	t.Run("return rejects missing or already returned loan", func(t *testing.T) {
		spec.Given().
			When("missing", domain.ReturnCopy{LoanID: "missing", ReturnedAt: due}, domain.DecideReturnCopy).
			ThenErrorIs(domain.ErrLoanNotFound)

		spec.Given(
			events.CopyCheckedOut{LoanID: "loan-1", PatronID: "p1", CopyID: "c1", CheckedOutAt: checkedOut, DueAt: due},
			events.CopyReturned{LoanID: "loan-1", PatronID: "p1", CopyID: "c1", ReturnedAt: due, Damaged: false, OverdueDays: 0},
		).When("loan-1", domain.ReturnCopy{LoanID: "loan-1", ReturnedAt: due.Add(time.Hour)}, domain.DecideReturnCopy).
			ThenErrorIs(domain.ErrLoanAlreadyReturned)
	})
}
