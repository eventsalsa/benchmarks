package domain_test

import (
	"testing"
	"time"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestReturnCopyWithReservation_Rule35(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	borrowerID := "22222222-2222-4222-8222-222222222222"
	patronBID := "33333333-3333-4333-8333-333333333333"
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(7 * 24 * time.Hour)
	reservationID := "55555555-5555-4555-8555-555555555555"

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
		DueAt:        dueAt,
	}
	reserved := v1.CopyReserved{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReservedAt:    checkedOutAt.Add(time.Hour),
		QueuePosition: 1,
	}
	onTimeReturn := dueAt.Add(-24 * time.Hour)
	onTimeEvent := v1.LoanReturnedOnTime{
		CopyID:      streamID,
		PatronID:    borrowerID,
		CheckoutRef: "checkout-1",
		ReturnRef:   "return-1",
		ReturnedAt:  onTimeReturn,
	}
	readyEvent := v1.ReservationReady{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReadyAt:       onTimeReturn,
	}

	// Rule 35: on-time return with a queued reservation emits LoanReturnedOnTime then ReservationReady.
	spec.Given(registered, checkedOut, reserved).When(streamID, domain.ReturnCopy{
		CopyID:     streamID,
		PatronID:   borrowerID,
		ReturnRef:  "return-1",
		ReturnedAt: onTimeReturn,
	}, domain.DecideReturnCopy).
		Then(onTimeEvent, readyEvent).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusReserved {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusReserved)
			}
			if state.ReadyReservationID != reservationID || state.ReadyPatronID != patronBID {
				t.Fatalf("ready hold = %q/%q, want %q/%q", state.ReadyReservationID, state.ReadyPatronID, reservationID, patronBID)
			}
			if len(state.Reservations) != 0 {
				t.Fatalf("reservation queue = %+v, want empty after promotion", state.Reservations)
			}
			if state.LastReturnRef != "return-1" {
				t.Fatalf("last_return_ref = %q, want return-1", state.LastReturnRef)
			}
		})

	lateReturn := dueAt.Add(25 * time.Hour)
	lateEvent := v1.LoanReturnedLate{
		CopyID:      streamID,
		PatronID:    borrowerID,
		CheckoutRef: "checkout-1",
		ReturnRef:   "return-late-1",
		ReturnedAt:  lateReturn,
		DueAt:       dueAt,
		DaysLate:    2,
		FeeCents:    100,
	}
	lateReadyEvent := v1.ReservationReady{
		CopyID:        streamID,
		ReservationID: reservationID,
		PatronID:      patronBID,
		ReadyAt:       lateReturn,
	}

	// Rule 35: late return with a queued reservation emits LoanReturnedLate then ReservationReady.
	spec.Given(registered, checkedOut, reserved).When(streamID, domain.ReturnCopy{
		CopyID:     streamID,
		PatronID:   borrowerID,
		ReturnRef:  "return-late-1",
		ReturnedAt: lateReturn,
	}, domain.DecideReturnCopy).
		Then(lateEvent, lateReadyEvent).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusReserved {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusReserved)
			}
			if state.ReadyReservationID != reservationID || state.ReadyPatronID != patronBID {
				t.Fatalf("ready hold = %q/%q, want %q/%q", state.ReadyReservationID, state.ReadyPatronID, reservationID, patronBID)
			}
		})
}

func TestReturnCopy_Rules13to19(t *testing.T) {
	spec := copySpec(t)
	streamID := "11111111-1111-4111-8111-111111111111"
	patronID := "22222222-2222-4222-8222-222222222222"
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(7 * 24 * time.Hour)

	registered := v1.CopyRegistered{
		CopyID:            streamID,
		ISBN:              "978-0134190440",
		Title:             "The Go Programming Language",
		DailyLateFeeCents: 50,
		MaxLoanDays:       7,
	}
	checkedOut := v1.CopyCheckedOut{
		CopyID:       streamID,
		PatronID:     patronID,
		CheckoutRef:  "checkout-1",
		CheckedOutAt: checkedOutAt,
		DueAt:        dueAt,
	}
	onTimeReturn := time.Date(2026, 1, 17, 9, 0, 0, 0, time.UTC)
	onTimeCmd := domain.ReturnCopy{
		CopyID:     streamID,
		PatronID:   patronID,
		ReturnRef:  "return-1",
		ReturnedAt: onTimeReturn,
	}
	onTimeEvent := v1.LoanReturnedOnTime{
		CopyID:      streamID,
		PatronID:    patronID,
		CheckoutRef: "checkout-1",
		ReturnRef:   "return-1",
		ReturnedAt:  onTimeReturn,
	}

	// Rule 13: missing copy is rejected with ErrCopyNotFound.
	spec.When(streamID, onTimeCmd, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotFound)

	// Rule 14: already available with matching last_return_ref is an idempotent no-op.
	spec.Given(registered, checkedOut, onTimeEvent).When(streamID, onTimeCmd, domain.DecideReturnCopy).ThenNoEvents()

	// Rule 15: available copy with a different return ref is rejected with ErrCopyNotCheckedOut.
	otherRef := onTimeCmd
	otherRef.ReturnRef = "return-2"
	spec.Given(registered, checkedOut, onTimeEvent).When(streamID, otherRef, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotCheckedOut)
	spec.Given(registered).When(streamID, onTimeCmd, domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotCheckedOut)

	// Rule 16: wrong patron is rejected with ErrNotBorrower.
	wrongPatron := onTimeCmd
	wrongPatron.PatronID = "33333333-3333-4333-8333-333333333333"
	spec.Given(registered, checkedOut).When(streamID, wrongPatron, domain.DecideReturnCopy).ThenErrorIs(domain.ErrNotBorrower)

	// Rule 17: return at exactly due_at is on time, clears loan, sets available and last_return_ref.
	spec.Given(registered, checkedOut).When(streamID, onTimeCmd, domain.DecideReturnCopy).
		Then(onTimeEvent).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusAvailable {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusAvailable)
			}
			if state.BorrowerPatronID != "" || state.CheckoutRef != "" || !state.DueAt.IsZero() {
				t.Fatalf("loan fields were not cleared: %+v", state)
			}
			if state.LastReturnRef != "return-1" {
				t.Fatalf("last_return_ref = %q, want return-1", state.LastReturnRef)
			}
		})

	// Rule 18: 2 days + 1 hour late rounds up to 3 days and fee_cents = days_late * daily_late_fee_cents.
	lateReturn := dueAt.Add(49 * time.Hour)
	lateCmd := domain.ReturnCopy{
		CopyID:     streamID,
		PatronID:   patronID,
		ReturnRef:  "return-late-1",
		ReturnedAt: lateReturn,
	}
	lateEvent := v1.LoanReturnedLate{
		CopyID:      streamID,
		PatronID:    patronID,
		CheckoutRef: "checkout-1",
		ReturnRef:   "return-late-1",
		ReturnedAt:  lateReturn,
		DueAt:       dueAt,
		DaysLate:    3,
		FeeCents:    150,
	}

	// Rule 18: a return one second after due_at still counts as at least 1 day late.
	oneSecondLate := dueAt.Add(time.Second)
	oneSecondCmd := lateCmd
	oneSecondCmd.ReturnRef = "return-late-min"
	oneSecondCmd.ReturnedAt = oneSecondLate
	spec.Given(registered, checkedOut).When(streamID, oneSecondCmd, domain.DecideReturnCopy).
		Then(v1.LoanReturnedLate{
			CopyID:      streamID,
			PatronID:    patronID,
			CheckoutRef: "checkout-1",
			ReturnRef:   "return-late-min",
			ReturnedAt:  oneSecondLate,
			DueAt:       dueAt,
			DaysLate:    1,
			FeeCents:    50,
		})

	// Rule 19: late return emits LoanReturnedLate with days_late/fee_cents and clears the loan.
	spec.Given(registered, checkedOut).When(streamID, lateCmd, domain.DecideReturnCopy).
		Then(lateEvent).
		ThenState(func(state domain.Copy) {
			if state.Status != domain.CopyStatusAvailable {
				t.Fatalf("status = %q, want %q", state.Status, domain.CopyStatusAvailable)
			}
			if state.BorrowerPatronID != "" || state.CheckoutRef != "" || !state.DueAt.IsZero() {
				t.Fatalf("loan fields were not cleared: %+v", state)
			}
			if state.LastReturnRef != "return-late-1" {
				t.Fatalf("last_return_ref = %q, want return-late-1", state.LastReturnRef)
			}
		})
}
