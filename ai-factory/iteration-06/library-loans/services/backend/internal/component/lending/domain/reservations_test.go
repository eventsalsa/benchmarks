package domain

import (
	"testing"
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func returnedLoan1Event(returnedAt time.Time) eventsv1.LoanReturned {
	return eventsv1.LoanReturned{
		CopyID:     "copy-1",
		LoanID:     "loan-1",
		PatronID:   "patron-1",
		ReturnedAt: formatEventTime(returnedAt),
	}
}

func checkedOutLoan2Event(checkedOutAt time.Time) eventsv1.CopyCheckedOut {
	return eventsv1.CopyCheckedOut{
		CopyID:       "copy-1",
		LoanID:       "loan-2",
		PatronID:     "patron-2",
		CheckedOutAt: formatEventTime(checkedOutAt),
		DueAt:        formatEventTime(checkedOutAt.Add(48 * time.Hour)),
	}
}

// Rule 15: ReserveCopy requires non-empty copy_id, reservation_id, patron_id, and non-zero reserved_at.
func TestRule15_ReserveCopyValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ReserveCopy)
	}{
		{name: "missing copy_id", mutate: func(cmd *ReserveCopy) { cmd.CopyID = "" }},
		{name: "missing reservation_id", mutate: func(cmd *ReserveCopy) { cmd.ReservationID = " " }},
		{name: "missing patron_id", mutate: func(cmd *ReserveCopy) { cmd.PatronID = "" }},
		{name: "zero reserved_at", mutate: func(cmd *ReserveCopy) { cmd.ReservedAt = time.Time{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validReserveCmd("res-1", "patron-2", testCheckedOutAt.Add(30*time.Minute))
			tc.mutate(&cmd)
			newSpec(t).
				Given(registeredEvent()).
				When("copy-1", cmd, DecideReserveCopy).
				ThenErrorIs(ErrInvalidReservation)
		})
	}
}

// Rule 16: ReserveCopy requires the copy to be registered.
func TestRule16_ReserveCopyUnknownCopy(t *testing.T) {
	newSpec(t).
		When("copy-1", validReserveCmd("res-1", "patron-2", testCheckedOutAt), DecideReserveCopy).
		ThenErrorIs(ErrCopyNotFound)
}

// Rule 17: Duplicate reservation_id or active same-patron reservation is an idempotent no-op.
func TestRule17_ReserveCopyIdempotentNoop(t *testing.T) {
	reservedAt := testCheckedOutAt.Add(30 * time.Minute)
	returnedAt := testDueAt.Add(-time.Hour)
	readyState := []Event{
		registeredEvent(),
		checkedOutEvent(),
		copyReservedEvent("res-1", "patron-2", 1, reservedAt),
		returnedLoan1Event(returnedAt),
		reservationReadyEvent("res-1", "patron-2", returnedAt),
	}

	t.Run("duplicate reservation_id in waiting state", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			When("copy-1", validReserveCmd("res-1", "patron-3", reservedAt.Add(time.Minute)), DecideReserveCopy).
			ThenNoEvents().
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusWaiting {
					t.Fatalf("expected waiting reservation, got %+v", state.Reservations["res-1"])
				}
			})
	})
	t.Run("duplicate reservation_id in ready state", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				returnedLoan1Event(returnedAt),
				reservationReadyEvent("res-1", "patron-2", returnedAt),
			).
			When("copy-1", validReserveCmd("res-1", "patron-2", reservedAt.Add(time.Minute)), DecideReserveCopy).
			ThenNoEvents().
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusReady {
					t.Fatalf("expected ready reservation, got %+v", state.Reservations["res-1"])
				}
			})
	})
	t.Run("duplicate reservation_id in cancelled state", func(t *testing.T) {
		cancelledAt := reservedAt.Add(time.Minute)
		newSpec(t).
			Given(registeredEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				reservationCancelledEvent("res-1", "patron-2", cancelledAt),
			).
			When("copy-1", validReserveCmd("res-1", "patron-2", reservedAt.Add(2*time.Minute)), DecideReserveCopy).
			ThenNoEvents().
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusCancelled {
					t.Fatalf("expected cancelled reservation, got %+v", state.Reservations["res-1"])
				}
			})
	})
	t.Run("duplicate reservation_id in fulfilled state", func(t *testing.T) {
		checkoutAt := returnedAt.Add(time.Minute)
		newSpec(t).
			Given(append(readyState, checkedOutLoan2Event(checkoutAt))...).
			When("copy-1", validReserveCmd("res-1", "patron-2", checkoutAt.Add(time.Minute)), DecideReserveCopy).
			ThenNoEvents().
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusFulfilled {
					t.Fatalf("expected fulfilled reservation, got %+v", state.Reservations["res-1"])
				}
			})
	})
	t.Run("same patron active waiting reservation", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			When("copy-1", validReserveCmd("res-2", "patron-2", reservedAt.Add(time.Minute)), DecideReserveCopy).
			ThenNoEvents()
	})
	t.Run("same patron active ready reservation", func(t *testing.T) {
		newSpec(t).
			Given(readyState...).
			When("copy-1", validReserveCmd("res-2", "patron-2", returnedAt.Add(time.Minute)), DecideReserveCopy).
			ThenNoEvents()
	})
	t.Run("same patron may reserve again after cancellation", func(t *testing.T) {
		reservedAgain := reservedAt.Add(2 * time.Minute)
		want := copyReservedEvent("res-2", "patron-2", 1, reservedAgain)
		newSpec(t).
			Given(registeredEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				reservationCancelledEvent("res-1", "patron-2", reservedAt.Add(time.Minute)),
			).
			When("copy-1", validReserveCmd("res-2", "patron-2", reservedAgain), DecideReserveCopy).
			Then(want).
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusCancelled {
					t.Fatalf("expected res-1 cancelled, got %+v", state.Reservations["res-1"])
				}
				if state.Reservations["res-2"].Status != ReservationStatusWaiting {
					t.Fatalf("expected res-2 waiting, got %+v", state.Reservations["res-2"])
				}
			})
	})
}

// Rule 18: A patron holding the copy's active loan cannot reserve it.
func TestRule18_ReserveCopyPatronAlreadyHoldsLoan(t *testing.T) {
	t.Run("active loan holder refused", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", validReserveCmd("res-1", "patron-1", testCheckedOutAt.Add(30*time.Minute)), DecideReserveCopy).
			ThenErrorIs(ErrPatronAlreadyHoldsLoan)
	})
	t.Run("other patron allowed while checked out", func(t *testing.T) {
		reservedAt := testCheckedOutAt.Add(30 * time.Minute)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", validReserveCmd("res-1", "patron-2", reservedAt), DecideReserveCopy).
			Then(copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusCheckedOut {
					t.Fatalf("expected copy to remain checked_out, got %q", state.Status)
				}
			})
	})
}

// Rule 19: ReserveCopy appends a waiting reservation with 1-based active queue position.
func TestRule19_ReserveCopyAppendsWaitingReservation(t *testing.T) {
	reservedAt := testCheckedOutAt.Add(30 * time.Minute)
	returnedAt := testDueAt.Add(-time.Hour)

	t.Run("first in queue", func(t *testing.T) {
		want := copyReservedEvent("res-1", "patron-2", 1, reservedAt)
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", validReserveCmd("res-1", "patron-2", reservedAt), DecideReserveCopy).
			Then(want).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusAvailable {
					t.Fatalf("expected copy status unchanged, got %q", state.Status)
				}
				reservation := state.Reservations["res-1"]
				if reservation.Status != ReservationStatusWaiting ||
					reservation.QueuePosition != 1 ||
					reservation.PatronID != "patron-2" ||
					!reservation.ReservedAt.Equal(reservedAt) {
					t.Fatalf("unexpected reservation record: %+v", reservation)
				}
			})
	})
	t.Run("second waiting reservation gets position 2", func(t *testing.T) {
		secondAt := reservedAt.Add(time.Minute)
		newSpec(t).
			Given(registeredEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			When("copy-1", validReserveCmd("res-2", "patron-3", secondAt), DecideReserveCopy).
			Then(copyReservedEvent("res-2", "patron-3", 2, secondAt))
	})
	t.Run("cancelled reservations are excluded and ready counts", func(t *testing.T) {
		cancelAt := reservedAt.Add(2 * time.Minute)
		newAt := reservedAt.Add(3 * time.Minute)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-ready", "patron-2", 1, reservedAt),
				copyReservedEvent("res-cancelled", "patron-3", 2, reservedAt.Add(time.Minute)),
				returnedLoan1Event(returnedAt),
				reservationReadyEvent("res-ready", "patron-2", returnedAt),
				reservationCancelledEvent("res-cancelled", "patron-3", cancelAt),
			).
			When("copy-1", validReserveCmd("res-4", "patron-4", newAt), DecideReserveCopy).
			Then(copyReservedEvent("res-4", "patron-4", 2, newAt)).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusReserved {
					t.Fatalf("expected reserved copy status preserved, got %q", state.Status)
				}
			})
	})
}

// Rule 20: CancelReservation validates reservation_id before the remaining fields.
func TestRule20_CancelReservationValidation(t *testing.T) {
	t.Run("missing reservation_id", func(t *testing.T) {
		cmd := validCancelCmd("", "patron-2", testCheckedOutAt)
		cmd.CopyID = ""
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideCancelReservation).
			ThenErrorIs(ErrInvalidReservationID)
	})
	cases := []struct {
		name   string
		mutate func(*CancelReservation)
	}{
		{name: "missing copy_id", mutate: func(cmd *CancelReservation) { cmd.CopyID = "" }},
		{name: "missing patron_id", mutate: func(cmd *CancelReservation) { cmd.PatronID = " " }},
		{name: "zero cancelled_at", mutate: func(cmd *CancelReservation) { cmd.CancelledAt = time.Time{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validCancelCmd("res-1", "patron-2", testCheckedOutAt)
			tc.mutate(&cmd)
			newSpec(t).
				Given(registeredEvent(), copyReservedEvent("res-1", "patron-2", 1, testCheckedOutAt)).
				When("copy-1", cmd, DecideCancelReservation).
				ThenErrorIs(ErrInvalidReservation)
		})
	}
}

// Rule 21: CancelReservation requires the copy to be registered.
func TestRule21_CancelReservationUnknownCopy(t *testing.T) {
	newSpec(t).
		When("copy-1", validCancelCmd("res-1", "patron-2", testCheckedOutAt), DecideCancelReservation).
		ThenErrorIs(ErrCopyNotFound)
}

// Rule 22: Cancelling a missing reservation is refused.
func TestRule22_CancelReservationNotFound(t *testing.T) {
	newSpec(t).
		Given(registeredEvent()).
		When("copy-1", validCancelCmd("res-missing", "patron-2", testCheckedOutAt), DecideCancelReservation).
		ThenErrorIs(ErrReservationNotFound)
}

// Rule 23: A reservation owned by another patron cannot be cancelled.
func TestRule23_CancelReservationNotOwned(t *testing.T) {
	reservedAt := testCheckedOutAt.Add(30 * time.Minute)
	newSpec(t).
		Given(registeredEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
		When("copy-1", validCancelCmd("res-1", "patron-3", reservedAt.Add(time.Minute)), DecideCancelReservation).
		ThenErrorIs(ErrReservationNotOwned)
}

// Rule 24: Cancelling an already cancelled or fulfilled reservation is a no-op.
func TestRule24_CancelReservationIdempotentNoop(t *testing.T) {
	reservedAt := testCheckedOutAt.Add(30 * time.Minute)
	cancelledAt := reservedAt.Add(time.Minute)
	t.Run("already cancelled", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				reservationCancelledEvent("res-1", "patron-2", cancelledAt),
			).
			When("copy-1", validCancelCmd("res-1", "patron-2", cancelledAt.Add(time.Minute)), DecideCancelReservation).
			ThenNoEvents().
			ThenState(func(state Copy) {
				reservation := state.Reservations["res-1"]
				if reservation.Status != ReservationStatusCancelled || !reservation.CancelledAt.Equal(cancelledAt) {
					t.Fatalf("expected original cancellation preserved, got %+v", reservation)
				}
			})
	})
	t.Run("already fulfilled", func(t *testing.T) {
		returnedAt := testDueAt.Add(-time.Hour)
		checkoutAt := returnedAt.Add(time.Minute)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				returnedLoan1Event(returnedAt),
				reservationReadyEvent("res-1", "patron-2", returnedAt),
				checkedOutLoan2Event(checkoutAt),
			).
			When("copy-1", validCancelCmd("res-1", "patron-2", checkoutAt.Add(time.Minute)), DecideCancelReservation).
			ThenNoEvents().
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusFulfilled {
					t.Fatalf("expected fulfilled reservation preserved, got %+v", state.Reservations["res-1"])
				}
			})
	})
}

// Rule 25: Cancelling waiting leaves copy status unchanged; cancelling ready releases the copy.
func TestRule25_CancelReservationTransitions(t *testing.T) {
	reservedAt := testCheckedOutAt.Add(30 * time.Minute)
	cancelledAt := reservedAt.Add(time.Hour)

	t.Run("cancelling waiting leaves checked_out copy unchanged", func(t *testing.T) {
		want := reservationCancelledEvent("res-1", "patron-2", cancelledAt)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			When("copy-1", validCancelCmd("res-1", "patron-2", cancelledAt), DecideCancelReservation).
			Then(want).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusCheckedOut || state.ActiveLoanID != "loan-1" {
					t.Fatalf("expected copy status unchanged, got %+v", state)
				}
				reservation := state.Reservations["res-1"]
				if reservation.Status != ReservationStatusCancelled || !reservation.CancelledAt.Equal(cancelledAt) {
					t.Fatalf("unexpected cancelled reservation: %+v", reservation)
				}
			})
	})
	t.Run("cancelling ready releases copy and keeps remaining waiting", func(t *testing.T) {
		returnedAt := testCheckedOutAt.Add(2 * time.Hour)
		secondAt := reservedAt.Add(10 * time.Minute)
		want := reservationCancelledEvent("res-1", "patron-2", returnedAt.Add(30*time.Minute))
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				copyReservedEvent("res-2", "patron-3", 2, secondAt),
				returnedLoan1Event(returnedAt),
				reservationReadyEvent("res-1", "patron-2", returnedAt),
			).
			When("copy-1", validCancelCmd("res-1", "patron-2", returnedAt.Add(30*time.Minute)), DecideCancelReservation).
			Then(want).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusAvailable {
					t.Fatalf("expected copy released to available, got %q", state.Status)
				}
				if state.Reservations["res-1"].Status != ReservationStatusCancelled {
					t.Fatalf("expected res-1 cancelled, got %+v", state.Reservations["res-1"])
				}
				if state.Reservations["res-2"].Status != ReservationStatusWaiting {
					t.Fatalf("expected res-2 to stay waiting, got %+v", state.Reservations["res-2"])
				}
			})
	})
}
