package domain_test

import (
	"testing"
	"time"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestCancelReservation_Rules30to34(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	borrowerID := "22222222-2222-4222-8222-222222222222"
	patronBID := "33333333-3333-4333-8333-333333333333"
	patronCID := "44444444-4444-4444-8444-444444444444"
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	reservedAt := checkedOutAt.Add(time.Hour)
	cancelledAt := reservedAt.Add(time.Hour)
	reservationID := "55555555-5555-4555-8555-555555555555"
	missingReservationID := "66666666-6666-4666-8666-666666666666"

	registered := v1.CopyRegistered{
		CopyID:            streamID,
		ISBN:              "978-0134190440",
		Title:             "The Go Programming Language",
		DailyLateFeeCents: 50,
		MaxLoanDays:       7,
	}
	checkedOut := v1.CopyCheckedOut{
		CopyID:       streamID,
		PatronID:     borrowerID,
		CheckoutRef:  "checkout-1",
		CheckedOutAt: checkedOutAt,
		DueAt:        checkedOutAt.Add(7 * 24 * time.Hour),
	}
	reserved := v1.CopyReserved{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReservedAt:    reservedAt,
		QueuePosition: 1,
	}
	cancelCmd := domain.CancelReservation{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		CancelledAt:   cancelledAt,
	}
	cancelled := v1.ReservationCancelled{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		CancelledAt:   cancelledAt,
	}
	returnedOnTime := v1.LoanReturnedOnTime{
		CopyID:      streamID,
		PatronID:    borrowerID,
		CheckoutRef: "checkout-1",
		ReturnRef:   "return-1",
		ReturnedAt:  checkedOutAt.Add(24 * time.Hour),
	}
	ready := v1.ReservationReady{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReadyAt:       returnedOnTime.ReturnedAt,
	}

	// Rule 30: missing copy is rejected with ErrCopyNotFound.
	spec.When(streamID, cancelCmd, domain.DecideCancelReservation).ThenErrorIs(domain.ErrCopyNotFound)

	// Rule 31: cancelling an already cancelled reservation is an idempotent no-op.
	spec.Given(registered, checkedOut, reserved, cancelled).
		When(streamID, cancelCmd, domain.DecideCancelReservation).ThenNoEvents()

	// Rule 32: cancelling an unknown reservation is rejected with ErrReservationNotFound.
	missingCmd := cancelCmd
	missingCmd.ReservationID = missingReservationID
	spec.Given(registered, checkedOut, reserved).
		When(streamID, missingCmd, domain.DecideCancelReservation).ThenErrorIs(domain.ErrReservationNotFound)

	// Rule 33: cancellation by a non-owner is rejected with ErrNotReservationOwner.
	wrongPatron := cancelCmd
	wrongPatron.PatronID = patronCID
	spec.Given(registered, checkedOut, reserved).
		When(streamID, wrongPatron, domain.DecideCancelReservation).ThenErrorIs(domain.ErrNotReservationOwner)

	// Rule 34: cancelling a queued reservation emits ReservationCancelled and records the cancellation.
	spec.Given(registered, checkedOut, reserved).When(streamID, cancelCmd, domain.DecideCancelReservation).
		Then(cancelled).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusCheckedOut {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusCheckedOut)
			}
			if len(state.Reservations) != 0 {
				t.Fatalf("queued reservations = %+v, want empty", state.Reservations)
			}
			if len(state.CancelledReservationIDs) != 1 || state.CancelledReservationIDs[0] != reservationID {
				t.Fatalf("cancelled reservation ids = %+v, want [%s]", state.CancelledReservationIDs, reservationID)
			}
		})

	// Rule 34: cancelling the ready reservation clears the ready hold and sets status available.
	spec.Given(registered, checkedOut, reserved, returnedOnTime, ready).
		When(streamID, cancelCmd, domain.DecideCancelReservation).
		Then(cancelled).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusAvailable {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusAvailable)
			}
			if state.ReadyReservationID != "" || state.ReadyPatronID != "" {
				t.Fatalf("ready hold was not cleared: %+v", state)
			}
			if len(state.Reservations) != 0 {
				t.Fatalf("queued reservations = %+v, want empty", state.Reservations)
			}
			if len(state.CancelledReservationIDs) != 1 || state.CancelledReservationIDs[0] != reservationID {
				t.Fatalf("cancelled reservation ids = %+v, want [%s]", state.CancelledReservationIDs, reservationID)
			}
		})
}
