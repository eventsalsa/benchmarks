package domain_test

import (
	"testing"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestRule13_ReturnCopy_InvalidIdentifiers(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}

	badCopy := domain.ReturnCopy{CopyID: "bad", LoanID: loanID1, PatronID: patronID1, ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, badCopy, domain.DecideReturnCopy).ThenErrorIs(domain.ErrInvalidCopyID)

	badLoan := domain.ReturnCopy{CopyID: copyID1, LoanID: "bad", PatronID: patronID1, ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, badLoan, domain.DecideReturnCopy).ThenErrorIs(domain.ErrInvalidLoanID)

	badPatron := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: "", ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, badPatron, domain.DecideReturnCopy).ThenErrorIs(domain.ErrInvalidPatronID)
}

func TestRule14_ReturnCopy_UnregisteredCopyNotFound(t *testing.T) {
	t.Parallel()
	cmd := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReturnedAt: timeT0}
	copySpec(t).When(copyID1, cmd, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotFound)
}

func TestRule15_ReturnCopy_DuplicateSameLoanAndPatronIsNoop(t *testing.T) {
	t.Parallel()
	returned := eventsv1.LoanReturned{
		CopyID:     copyID1,
		LoanID:     loanID1,
		PatronID:   patronID1,
		ReturnedAt: timeT0,
		DueAt:      timeDue1Day,
		LateDays:   0,
	}
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day), returned}
	cmd := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReturnedAt: "2026-01-03T10:00:00Z"}
	copySpec(t).Given(given...).When(copyID1, cmd, domain.DecideReturnCopy).ThenNoEvents()
}

func TestRule16_ReturnCopy_AvailableWithoutMatchingHistoryNotCheckedOut(t *testing.T) {
	t.Parallel()
	neverCheckedOut := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReturnedAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, neverCheckedOut, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotCheckedOut)

	returned := eventsv1.LoanReturned{
		CopyID:     copyID1,
		LoanID:     loanID1,
		PatronID:   patronID1,
		ReturnedAt: timeT0,
		DueAt:      timeDue1Day,
		LateDays:   0,
	}
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day), returned}
	otherLoan := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID2, PatronID: patronID1, ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, otherLoan, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotCheckedOut)

	otherPatron := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, otherPatron, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotCheckedOut)
}

func TestRule17_ReturnCopy_WrongBorrowerOrLoanRejected(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}

	wrongLoan := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID2, PatronID: patronID1, ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, wrongLoan, domain.DecideReturnCopy).ThenErrorIs(domain.ErrWrongBorrowerOrLoan)

	wrongPatron := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, ReturnedAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, wrongPatron, domain.DecideReturnCopy).ThenErrorIs(domain.ErrWrongBorrowerOrLoan)
}

func TestRule18_ReturnCopy_OnOrBeforeDueAtHasZeroLateDays(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}
	for _, returnedAt := range []string{
		"2026-01-01T12:00:00Z",
		timeDue1Day,
	} {
		cmd := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReturnedAt: returnedAt}
		copySpec(t).Given(given...).When(copyID1, cmd, domain.DecideReturnCopy).Then(eventsv1.LoanReturned{
			CopyID:     copyID1,
			LoanID:     loanID1,
			PatronID:   patronID1,
			ReturnedAt: returnedAt,
			DueAt:      timeDue1Day,
			LateDays:   0,
		}).ThenState(func(state domain.CopyState) {
			if state.Status != domain.CopyStatusAvailable {
				t.Fatalf("status = %q, want available", state.Status)
			}
			if state.LastLoanID != loanID1 || state.LastBorrowerID != patronID1 {
				t.Fatalf("last loan/patron = %q/%q", state.LastLoanID, state.LastBorrowerID)
			}
			if state.LoanID != "" || state.PatronID != "" {
				t.Fatalf("current loan/patron not cleared: %+v", state)
			}
		})
	}
}

func TestRule19_ReturnCopy_AfterDueAtUsesCeilDaysMinimumOne(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}
	cases := []struct {
		returnedAt string
		lateDays   int64
	}{
		{"2026-01-02T10:00:01Z", 1},
		{"2026-01-02T23:59:59Z", 1},
		{"2026-01-03T10:00:00Z", 1},
		{"2026-01-03T10:00:01Z", 2},
		{"2026-01-05T11:00:00Z", 4},
	}
	for _, tc := range cases {
		cmd := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReturnedAt: tc.returnedAt}
		copySpec(t).Given(given...).When(copyID1, cmd, domain.DecideReturnCopy).Then(
			eventsv1.LoanReturned{
				CopyID:     copyID1,
				LoanID:     loanID1,
				PatronID:   patronID1,
				ReturnedAt: tc.returnedAt,
				DueAt:      timeDue1Day,
				LateDays:   tc.lateDays,
			},
			eventsv1.LateReturnRecorded{
				CopyID:     copyID1,
				LoanID:     loanID1,
				PatronID:   patronID1,
				LateDays:   tc.lateDays,
				ReturnedAt: tc.returnedAt,
			},
		).ThenState(func(state domain.CopyState) {
			if state.Status != domain.CopyStatusAvailable {
				t.Fatalf("status = %q, want available", state.Status)
			}
			if state.LastLoanID != loanID1 || state.LastBorrowerID != patronID1 || state.ReturnedAt != tc.returnedAt {
				t.Fatalf("returned state = %+v", state)
			}
		})
	}
}
