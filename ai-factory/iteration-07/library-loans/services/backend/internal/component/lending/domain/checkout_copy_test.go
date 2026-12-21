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

func decideCheckout(state domain.CopyState, cmd domain.CheckoutCopy) ([]eventsv1.Event, error) {
	return domain.DecideCheckoutCopy(state, cmd, nil)
}

func decideCheckoutWithReady(ready *domain.ReadyReservation) func(domain.CopyState, domain.CheckoutCopy) ([]eventsv1.Event, error) {
	return func(state domain.CopyState, cmd domain.CheckoutCopy) ([]eventsv1.Event, error) {
		return domain.DecideCheckoutCopy(state, cmd, ready)
	}
}

func TestRule07_CheckoutCopy_InvalidIdentifiers(t *testing.T) {
	t.Parallel()
	badCopy := domain.CheckoutCopy{CopyID: "bad", LoanID: loanID1, PatronID: patronID1, LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, badCopy, decideCheckout).ThenErrorIs(domain.ErrInvalidCopyID)

	badLoan := domain.CheckoutCopy{CopyID: copyID1, LoanID: "", PatronID: patronID1, LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, badLoan, decideCheckout).ThenErrorIs(domain.ErrInvalidLoanID)

	badPatron := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: "nope", LoanDays: 7, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, badPatron, decideCheckout).ThenErrorIs(domain.ErrInvalidPatronID)
}

func TestRule08_CheckoutCopy_LoanDurationBounds(t *testing.T) {
	t.Parallel()
	for _, days := range []int{-1, 0, 31, 60} {
		cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: days, CheckedOutAt: timeT0}
		copySpec(t).Given(registeredCopy()).When(copyID1, cmd, decideCheckout).ThenErrorIs(domain.ErrInvalidLoanDuration)
	}
	for _, tc := range []struct {
		days int
		due  string
	}{
		{1, timeDue1Day},
		{30, timeDue30},
	} {
		cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: tc.days, CheckedOutAt: timeT0}
		copySpec(t).Given(registeredCopy()).When(copyID1, cmd, decideCheckout).Then(eventsv1.CopyCheckedOut{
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
	copySpec(t).When(copyID1, cmd, decideCheckout).ThenErrorIs(domain.ErrCopyNotFound)
}

func TestRule10_CheckoutCopy_EmitsCopyCheckedOutWithDueAt(t *testing.T) {
	t.Parallel()
	cmd := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: 14, CheckedOutAt: timeT0}
	copySpec(t).Given(registeredCopy()).When(copyID1, cmd, decideCheckout).Then(eventsv1.CopyCheckedOut{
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
	copySpec(t).Given(given...).When(copyID1, cmd, decideCheckout).ThenNoEvents()
}

func TestRule12_CheckoutCopy_AlreadyCheckedOutDifferentLoanOrPatronRejected(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}

	diffLoan := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID2, PatronID: patronID1, LoanDays: 1, CheckedOutAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, diffLoan, decideCheckout).ThenErrorIs(domain.ErrCopyAlreadyCheckedOut)

	diffPatron := domain.CheckoutCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, LoanDays: 1, CheckedOutAt: timeT0}
	copySpec(t).Given(given...).When(copyID1, diffPatron, decideCheckout).ThenErrorIs(domain.ErrCopyAlreadyCheckedOut)
}

func TestRule38_CheckoutCopy_ReadyReservationMustMatch(t *testing.T) {
	t.Parallel()
	ready := &domain.ReadyReservation{ReservationID: reservationID1, PatronID: patronID2}

	missingReservation := domain.CheckoutCopy{
		CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, LoanDays: 7, CheckedOutAt: timeT0,
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, missingReservation, decideCheckoutWithReady(ready)).
		ThenErrorIs(domain.ErrCopyReservedForAnotherPatron)

	wrongReservation := domain.CheckoutCopy{
		CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, ReservationID: reservationID2, LoanDays: 7, CheckedOutAt: timeT0,
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, wrongReservation, decideCheckoutWithReady(ready)).
		ThenErrorIs(domain.ErrCopyReservedForAnotherPatron)

	wrongPatron := domain.CheckoutCopy{
		CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReservationID: reservationID1, LoanDays: 7, CheckedOutAt: timeT0,
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, wrongPatron, decideCheckoutWithReady(ready)).
		ThenErrorIs(domain.ErrCopyReservedForAnotherPatron)

	invalidReservation := domain.CheckoutCopy{
		CopyID: copyID1, LoanID: loanID1, PatronID: patronID2, ReservationID: "not-a-uuid", LoanDays: 7, CheckedOutAt: timeT0,
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, invalidReservation, decideCheckoutWithReady(ready)).
		ThenErrorIs(domain.ErrInvalidReservationID)
	copySpec(t).Given(registeredCopy()).When(copyID1, invalidReservation, decideCheckout).
		ThenErrorIs(domain.ErrInvalidReservationID)
}

func TestRule39_CheckoutCopy_MatchingReadyReservationEmitsClaimRequested(t *testing.T) {
	t.Parallel()
	ready := &domain.ReadyReservation{ReservationID: reservationID1, PatronID: patronID2}
	cmd := domain.CheckoutCopy{
		CopyID:        copyID1,
		LoanID:        loanID1,
		PatronID:      patronID2,
		ReservationID: reservationID1,
		LoanDays:      14,
		CheckedOutAt:  timeT0,
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, cmd, decideCheckoutWithReady(ready)).Then(
		eventsv1.CopyCheckedOut{
			CopyID:       copyID1,
			LoanID:       loanID1,
			PatronID:     patronID2,
			CheckedOutAt: timeT0,
			DueAt:        timeDue14,
		},
		eventsv1.ReservationClaimRequested{
			CopyID:        copyID1,
			ReservationID: reservationID1,
			LoanID:        loanID1,
			PatronID:      patronID2,
			ClaimedAt:     timeT0,
		},
	).ThenState(func(state domain.CopyState) {
		if state.Status != domain.CopyStatusCheckedOut || state.LoanID != loanID1 || state.PatronID != patronID2 {
			t.Fatalf("state = %+v, want checked out under claiming patron", state)
		}
	})

	// A valid reservation_id supplied with no ready hold does not emit a claim request.
	noHold := domain.CheckoutCopy{
		CopyID:        copyID1,
		LoanID:        loanID1,
		PatronID:      patronID2,
		ReservationID: reservationID1,
		LoanDays:      14,
		CheckedOutAt:  timeT0,
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, noHold, decideCheckout).Then(eventsv1.CopyCheckedOut{
		CopyID:       copyID1,
		LoanID:       loanID1,
		PatronID:     patronID2,
		CheckedOutAt: timeT0,
		DueAt:        timeDue14,
	})
}
