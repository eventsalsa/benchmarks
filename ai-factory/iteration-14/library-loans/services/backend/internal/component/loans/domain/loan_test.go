package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
)

func TestLoanDecider(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	due := now.Add(14 * 24 * time.Hour)
	spec := spectest.For(t, domain.InitialLoan, domain.EvolveLoan)

	checkedOut := eventsv1.CopyCheckedOut{
		LoanID:       "l-1",
		PatronID:     "p-1",
		CopyID:       "c-1",
		CheckedOutAt: now,
		DueAt:        due,
	}

	t.Run("checkout enforces 14-day due date", func(t *testing.T) {
		spec.Given().
			When("l-1", domain.CheckoutCopy{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				CheckedOutAt: now, PatronStatus: "active", CopyStatus: "available", ActiveLoanCount: 4,
			}, domain.DecideCheckoutCopy).
			Then(checkedOut).
			ThenState(func(s domain.Loan) {
				if s.Status != domain.LoanStatusActive || !s.DueAt.Equal(due) {
					t.Fatalf("unexpected loan state: %+v", s)
				}
			})
	})

	t.Run("checkout rejects ineligible patron unavailable copy and loan limit", func(t *testing.T) {
		for _, status := range []string{"", "suspended", "erased"} {
			spec.Given().
				When("l-1", domain.CheckoutCopy{
					LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
					CheckedOutAt: now, PatronStatus: status, CopyStatus: "available", ActiveLoanCount: 0,
				}, domain.DecideCheckoutCopy).
				ThenErrorIs(domain.ErrPatronNotEligible)
		}

		for _, status := range []string{"", "checked_out", "quarantined", "retired"} {
			spec.Given().
				When("l-1", domain.CheckoutCopy{
					LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
					CheckedOutAt: now, PatronStatus: "active", CopyStatus: status, ActiveLoanCount: 0,
				}, domain.DecideCheckoutCopy).
				ThenErrorIs(domain.ErrCopyNotAvailable)
		}

		spec.Given().
			When("l-1", domain.CheckoutCopy{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				CheckedOutAt: now, PatronStatus: "active", CopyStatus: "available", ActiveLoanCount: 5,
			}, domain.DecideCheckoutCopy).
			ThenErrorIs(domain.ErrPatronLoanLimitExceeded)
	})

	t.Run("return intact on-time", func(t *testing.T) {
		retAt := due.Add(-1 * time.Hour)
		spec.Given(checkedOut).
			When("l-1", domain.ReturnCopy{LoanID: "l-1", Damaged: false, ReturnedAt: retAt}, domain.DecideReturnCopy).
			Then(eventsv1.CopyReturned{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				DueAt: due, ReturnedAt: retAt, OverdueDays: 0, Damaged: false,
			})
	})

	t.Run("return damaged on-time", func(t *testing.T) {
		retAt := due
		spec.Given(checkedOut).
			When("l-1", domain.ReturnCopy{LoanID: "l-1", Damaged: true, ReturnedAt: retAt}, domain.DecideReturnCopy).
			Then(eventsv1.CopyReturned{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				DueAt: due, ReturnedAt: retAt, OverdueDays: 0, Damaged: true,
			})
	})

	t.Run("return intact overdue floors partial days", func(t *testing.T) {
		// 3 days and 23 hours overdue -> floor = 3
		retAt := due.Add(3*24*time.Hour + 23*time.Hour)
		spec.Given(checkedOut).
			When("l-1", domain.ReturnCopy{LoanID: "l-1", Damaged: false, ReturnedAt: retAt}, domain.DecideReturnCopy).
			Then(eventsv1.CopyReturned{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				DueAt: due, ReturnedAt: retAt, OverdueDays: 3, Damaged: false,
			})
	})

	t.Run("return damaged and overdue", func(t *testing.T) {
		retAt := due.Add(5 * 24 * time.Hour)
		spec.Given(checkedOut).
			When("l-1", domain.ReturnCopy{LoanID: "l-1", Damaged: true, ReturnedAt: retAt}, domain.DecideReturnCopy).
			Then(eventsv1.CopyReturned{
				LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				DueAt: due, ReturnedAt: retAt, OverdueDays: 5, Damaged: true,
			})
	})

	t.Run("return rejects missing already returned and timestamp before checkout", func(t *testing.T) {
		spec.Given().
			When("l-missing", domain.ReturnCopy{LoanID: "l-missing", ReturnedAt: now}, domain.DecideReturnCopy).
			ThenErrorIs(domain.ErrLoanNotFound)

		spec.Given(checkedOut, eventsv1.CopyReturned{
			LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", DueAt: due, ReturnedAt: due,
		}).
			When("l-1", domain.ReturnCopy{LoanID: "l-1", ReturnedAt: due.Add(time.Hour)}, domain.DecideReturnCopy).
			ThenErrorIs(domain.ErrLoanAlreadyReturned)

		spec.Given(checkedOut).
			When("l-1", domain.ReturnCopy{LoanID: "l-1", ReturnedAt: now.Add(-time.Hour)}, domain.DecideReturnCopy).
			ThenErrorIs(domain.ErrInvalidLoanDetails)
	})
}

func TestSyncDeciders(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("patron eligibility never resurrects erased", func(t *testing.T) {
		spec := spectest.For(t, domain.InitialPatronEligibility, domain.EvolvePatronEligibility)
		spec.Given(eventsv1.PatronEligibilitySynced{PatronID: "p-1", Status: "erased", UpdatedAt: now}).
			When("p-1", domain.SyncPatronEligibility{PatronID: "p-1", Status: "active", UpdatedAt: now.Add(time.Hour)}, domain.DecideSyncPatronEligibility).
			ThenNoEvents()
	})

	t.Run("copy availability never resurrects retired", func(t *testing.T) {
		spec := spectest.For(t, domain.InitialCopyAvailability, domain.EvolveCopyAvailability)
		spec.Given(eventsv1.CopyAvailabilitySynced{CopyID: "c-1", Status: "retired", UpdatedAt: now}).
			When("c-1", domain.SyncCopyAvailability{CopyID: "c-1", Status: "available", UpdatedAt: now.Add(time.Hour)}, domain.DecideSyncCopyAvailability).
			ThenNoEvents()
	})
}
