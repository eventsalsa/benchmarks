package domain_test

import (
	"testing"
	"time"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestReserveCopy_Rules25to29(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	borrowerID := "22222222-2222-4222-8222-222222222222"
	patronBID := "33333333-3333-4333-8333-333333333333"
	patronCID := "44444444-4444-4444-8444-444444444444"
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	reservedAt := checkedOutAt.Add(time.Hour)
	reservationID := "55555555-5555-4555-8555-555555555555"
	secondReservationID := "66666666-6666-4666-8666-666666666666"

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
	cmd := domain.ReserveCopy{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReservedAt:    reservedAt,
	}
	reserved := v1.CopyReserved{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReservedAt:    reservedAt,
		QueuePosition: 1,
	}
	secondCmd := domain.ReserveCopy{
		CopyID:        streamID,
		ReservationID: secondReservationID,
		PatronID:      patronCID,
		ReservedAt:    reservedAt.Add(time.Minute),
	}
	secondReserved := v1.CopyReserved{
		CopyID:        streamID,
		ReservationID: secondReservationID,
		PatronID:      patronCID,
		ReservedAt:    reservedAt.Add(time.Minute),
		QueuePosition: 2,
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

	// Rule 25: missing copy is rejected with ErrCopyNotFound.
	spec.When(streamID, cmd, domain.DecideReserveCopy).ThenErrorIs(domain.ErrCopyNotFound)

	// Rule 26: reserving a reservation already queued is an idempotent no-op.
	spec.Given(registered, checkedOut, reserved).When(streamID, cmd, domain.DecideReserveCopy).ThenNoEvents()

	// Rule 26: reserving the reservation already ready is an idempotent no-op.
	spec.Given(registered, checkedOut, reserved, returnedOnTime, ready).
		When(streamID, cmd, domain.DecideReserveCopy).ThenNoEvents()

	// Rule 27: reserving an available copy is rejected with ErrCopyAvailableForCheckout.
	spec.Given(registered).When(streamID, cmd, domain.DecideReserveCopy).ThenErrorIs(domain.ErrCopyAvailableForCheckout)

	// Rule 28: patron already queued is rejected with ErrReservationAlreadyActive.
	duplicatePatron := cmd
	duplicatePatron.ReservationID = secondReservationID
	spec.Given(registered, checkedOut, reserved).
		When(streamID, duplicatePatron, domain.DecideReserveCopy).ThenErrorIs(domain.ErrReservationAlreadyActive)

	// Rule 28: patron already holding the ready reservation is rejected with ErrReservationAlreadyActive.
	spec.Given(registered, checkedOut, reserved, returnedOnTime, ready).
		When(streamID, duplicatePatron, domain.DecideReserveCopy).ThenErrorIs(domain.ErrReservationAlreadyActive)

	// Rule 29: reservation on a checked-out copy emits CopyReserved with queue_position 1.
	spec.Given(registered, checkedOut).When(streamID, cmd, domain.DecideReserveCopy).
		Then(reserved).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusCheckedOut {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusCheckedOut)
			}
			if len(state.Reservations) != 1 || state.Reservations[0].ReservationID != reservationID {
				t.Fatalf("unexpected reservation queue: %+v", state.Reservations)
			}
			if state.Reservations[0].QueuePosition != 1 {
				t.Fatalf("queue_position = %d, want 1", state.Reservations[0].QueuePosition)
			}
		})

	// Rule 29: a second queued reservation receives the next queue_position.
	spec.Given(registered, checkedOut, reserved).When(streamID, secondCmd, domain.DecideReserveCopy).
		Then(secondReserved).
		ThenState(func(state domain.Copy) {
			if len(state.Reservations) != 2 {
				t.Fatalf("reservation count = %d, want 2", len(state.Reservations))
			}
			if state.Reservations[1].QueuePosition != 2 {
				t.Fatalf("second queue_position = %d, want 2", state.Reservations[1].QueuePosition)
			}
		})
}
