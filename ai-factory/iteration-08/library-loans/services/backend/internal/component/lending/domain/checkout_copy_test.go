package domain_test

import (
	"testing"
	"time"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestCheckoutCopyWithReservation_Rules36to37(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	borrowerID := "22222222-2222-4222-8222-222222222222"
	readyPatronID := "33333333-3333-4333-8333-333333333333"
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	maxLoanDays := int64(7)
	dueAt := checkedOutAt.Add(time.Duration(maxLoanDays) * 24 * time.Hour)
	reservationID := "55555555-5555-4555-8555-555555555555"

	registered := v1.CopyRegistered{
		CopyID:            streamID,
		ISBN:              "978-0134190440",
		Title:             "The Go Programming Language",
		DailyLateFeeCents: 50,
		MaxLoanDays:       maxLoanDays,
	}
	checkedOut := v1.CopyCheckedOut{
		CopyID:       streamID,
		PatronID:     borrowerID,
		CheckoutRef:  "checkout-1",
		CheckedOutAt: checkedOutAt,
		DueAt:        dueAt,
	}
	reserved := v1.CopyReserved{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      readyPatronID,
		ReservedAt:    checkedOutAt.Add(time.Hour),
		QueuePosition: 1,
	}
	returnedAt := checkedOutAt.Add(24 * time.Hour)
	returnedOnTime := v1.LoanReturnedOnTime{
		CopyID:      streamID,
		PatronID:    borrowerID,
		CheckoutRef: "checkout-1",
		ReturnRef:   "return-1",
		ReturnedAt:  returnedAt,
	}
	ready := v1.ReservationReady{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      readyPatronID,
		ReadyAt:       returnedAt,
	}
	claimAt := returnedAt.Add(time.Hour)
	readyCheckoutCmd := domain.CheckoutCopy{
		CopyID:       streamID,
		PatronID:     readyPatronID,
		CheckoutRef:  "checkout-2",
		CheckedOutAt: claimAt,
	}

	// Rule 36: checkout on a reserved copy by a different patron is rejected.
	wrongPatronCmd := readyCheckoutCmd
	wrongPatronCmd.PatronID = borrowerID
	spec.Given(registered, checkedOut, reserved, returnedOnTime, ready).
		When(streamID, wrongPatronCmd, domain.DecideCheckoutCopy).
		ThenErrorIs(domain.ErrCopyReservedForAnotherPatron)

	// Rule 37: the ready patron claims the reservation then checks out the copy.
	claimed := v1.ReservationClaimed{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      readyPatronID,
		ClaimedAt:     claimAt,
	}
	claimedCheckout := v1.CopyCheckedOut{
		CopyID:       streamID,
		PatronID:     readyPatronID,
		CheckoutRef:  readyCheckoutCmd.CheckoutRef,
		CheckedOutAt: claimAt,
		DueAt:        claimAt.Add(time.Duration(maxLoanDays) * 24 * time.Hour),
	}
	spec.Given(registered, checkedOut, reserved, returnedOnTime, ready).
		When(streamID, readyCheckoutCmd, domain.DecideCheckoutCopy).
		Then(claimed, claimedCheckout).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusCheckedOut {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusCheckedOut)
			}
			if state.ReadyReservationID != "" || state.ReadyPatronID != "" {
				t.Fatalf("ready hold was not cleared: %+v", state)
			}
			if state.BorrowerPatronID != readyPatronID || state.CheckoutRef != readyCheckoutCmd.CheckoutRef {
				t.Fatalf("unexpected loan fields: %+v", state)
			}
			if !state.DueAt.Equal(claimedCheckout.DueAt) {
				t.Fatalf("due_at = %s, want %s", state.DueAt, claimedCheckout.DueAt)
			}
		})
}

func TestCheckoutCopy_Rules8to12(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	patronID := "22222222-2222-4222-8222-222222222222"
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	maxLoanDays := int64(7)
	dueAt := checkedOutAt.Add(time.Duration(maxLoanDays) * 24 * time.Hour)

	registered := v1.CopyRegistered{
		CopyID:            streamID,
		ISBN:              "978-0134190440",
		Title:             "The Go Programming Language",
		DailyLateFeeCents: 50,
		MaxLoanDays:       maxLoanDays,
	}
	cmd := domain.CheckoutCopy{
		CopyID:       streamID,
		PatronID:     patronID,
		CheckoutRef:  "checkout-1",
		CheckedOutAt: checkedOutAt,
	}
	checkedOut := v1.CopyCheckedOut{
		CopyID:       cmd.CopyID,
		PatronID:     cmd.PatronID,
		CheckoutRef:  cmd.CheckoutRef,
		CheckedOutAt: cmd.CheckedOutAt,
		DueAt:        dueAt,
	}

	// Rule 8: missing copy is rejected with ErrCopyNotFound.
	spec.When(streamID, cmd, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrCopyNotFound)

	// Rule 9: same checkout ref and patron while checked out is an idempotent no-op.
	spec.Given(registered, checkedOut).When(streamID, cmd, domain.DecideCheckoutCopy).ThenNoEvents()

	// Rule 10: already checked out with a different checkout ref is rejected with ErrCopyUnavailable.
	otherRef := cmd
	otherRef.CheckoutRef = "checkout-2"
	spec.Given(registered, checkedOut).When(streamID, otherRef, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrCopyUnavailable)

	// Rule 10: already checked out to a different patron is rejected with ErrCopyUnavailable.
	otherPatron := cmd
	otherPatron.PatronID = "33333333-3333-4333-8333-333333333333"
	spec.Given(registered, checkedOut).When(streamID, otherPatron, domain.DecideCheckoutCopy).ThenErrorIs(domain.ErrCopyUnavailable)

	// Rules 11 and 12: checkout sets loan fields and due date, and emits CopyCheckedOut.
	spec.Given(registered).When(streamID, cmd, domain.DecideCheckoutCopy).
		Then(checkedOut).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusCheckedOut {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusCheckedOut)
			}
			if state.BorrowerPatronID != patronID || state.CheckoutRef != cmd.CheckoutRef {
				t.Fatalf("unexpected loan fields: %+v", state)
			}
			if !state.DueAt.Equal(dueAt) {
				t.Fatalf("due_at = %s, want %s", state.DueAt, dueAt)
			}
		})
}
