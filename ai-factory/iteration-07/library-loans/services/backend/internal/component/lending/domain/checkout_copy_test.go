package domain_test

import (
	"testing"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func registeredCopy() eventsv1.CopyRegistered {
	return eventsv1.CopyRegistered{CopyID: copyID1, ISBN: "9780306406157", Title: "Dune", RegisteredAt: timeT0}
}

func checkedOutCopy(loanID, patronID, checkedOutAt, dueAt string) eventsv1.CopyCheckedOut {
	return eventsv1.CopyCheckedOut{
		CopyID:       copyID1,
		LoanID:       loanID,
		PatronID:     patronID,
		CheckedOutAt: checkedOutAt,
		DueAt:        dueAt,
	}
}

func TestRule07_CheckoutCopy_InvalidIdentifiers(t *testing.T) {
	t.Parallel()
	badCopy := domain.CheckoutCopy{CopyID: "bad", LoanID: loanID1, PatronID: patronID1, LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, badCopy, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidCopyID)

	badLoan := domain.CheckoutCopy{CopyID: copyID1, LoanID: "", PatronID: patronID1, LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, badLoan, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidLoanID)

	badPatron := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: "nope", LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, badPatron, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidPatronID)
}

func TestRule08_CheckoutCopy_LoanDurationBounds(t *testing.T) {
	t.Parallel()
	for _, days := range []int{-1, 0, 31, 60} {
		cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: days, CheckedOutAt: timeT0}
		copySpec(t).Given(registeredCopy()).When(copyID1, cmd, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrInvalidLoanDuration)
	}
	for _, tc := range []struct {
		days int
		due  string
	}{
		{1, timeDue1Day},
		{30, timeDue30},
	} {
		cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: tc.days, CheckedOutAt: timeT0}
		copySpec(t).Given(registeredCopy()).When(copyID1, cmd, domain.DecideCheckoutCopy).Then(eventsv1.CopyCheckedOut{
			CopyID:       copyID1,
			LoanID:       loanID1,
			PatronID:     patronID1,
			CheckedOutAt: timeT0,
			DueAt:        tc.due,
		})
	}
}

func TestRule09_CheckoutCopy_UnregisteredCopyNotFound(t *testing.T) {
	t.Parallel()
	cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).When(copyID1, cmd, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrCopyNotFound)
}

func TestRule10_CheckoutCopy_EmitsCopyCheckedOutWithDueAt(t *testing.T) {
	t.Parallel()
	cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: 14, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, cmd, domain.DecideCheckoutCopy).Then(eventsv1.CopyCheckedOut{
		CopyID:       copyID1,
		LoanID:       loanID1,
		PatronID:     patronID1,
		CheckedOutAt: timeT0,
		DueAt:        timeDue14,
	}).ThenState(func(state domain.CopyState) {
		if state.Status != domain.CopyStatusCheckedOut || state.LoanID != loanID1 || state.PatronID != patronID1 {
			t.Fatalf("state = %+v, want checked out under loan/patron", state)
		}
		if state.DueAt != timeDue14 {
			t.Fatalf("due_at = %q, want %q", state.DueAt, timeDue14)
		}
	})
}

func TestRule11_CheckoutCopy_DuplicateSameLoanAndPatronIsNoop(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}
	cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: 1, CheckedOutAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, cmd, domain.DecideCheckoutCopy).ThenNoEvents()
}

func TestRule12_CheckoutCopy_AlreadyCheckedOutDifferentLoanOrPatronRejected(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}

	diffLoan := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID2, PatronID: patronID1, LoanDays: 1, CheckedOutAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, diffLoan, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrCopyAlreadyCheckedOut)

	diffPatron := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, LoanDays: 1, CheckedOutAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, diffPatron, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrCopyAlreadyCheckedOut)
}
