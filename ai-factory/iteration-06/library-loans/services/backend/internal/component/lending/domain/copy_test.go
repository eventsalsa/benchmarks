package domain

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

var (
	testRegisteredAt = time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	testCheckedOutAt = time.Date(2026, 1, 10, 10, 0, 0, 0, time.UTC)
	testDueAt        = testCheckedOutAt.Add(48 * time.Hour)
)

func newSpec(t *testing.T) *spectest.Spec[Copy, Event] {
	t.Helper()
	return spectest.For[Copy, Event](t, Decider{}.Initial, Decider{}.Evolve)
}

func registeredEvent() eventsv1.CopyRegistered {
	return eventsv1.CopyRegistered{
		CopyID:       "copy-1",
		Title:        "Dune",
		ISBN:         "9780441013593",
		RegisteredAt: formatEventTime(testRegisteredAt),
	}
}

func checkedOutEvent() eventsv1.CopyCheckedOut {
	return eventsv1.CopyCheckedOut{
		CopyID:       "copy-1",
		LoanID:       "loan-1",
		PatronID:     "patron-1",
		CheckedOutAt: formatEventTime(testCheckedOutAt),
		DueAt:        formatEventTime(testDueAt),
	}
}

func validRegisterCmd() RegisterCopy {
	return RegisterCopy{CopyID: "copy-1", Title: "Dune", ISBN: "9780441013593", RegisteredAt: testRegisteredAt}
}

func validCheckoutCmd() CheckoutCopy {
	return CheckoutCopy{
		CopyID:       "copy-1",
		LoanID:       "loan-1",
		PatronID:     "patron-1",
		CheckedOutAt: testCheckedOutAt,
		DueAt:        testDueAt,
	}
}

func validReturnCmd(returnedAt time.Time) ReturnCopy {
	return ReturnCopy{CopyID: "copy-1", LoanID: "loan-1", ReturnedAt: returnedAt}
}

func copyReservedEvent(reservationID, patronID string, queuePosition int64, reservedAt time.Time) eventsv1.CopyReserved {
	return eventsv1.CopyReserved{
		CopyID:        "copy-1",
		ReservationID: reservationID,
		PatronID:      patronID,
		QueuePosition: queuePosition,
		ReservedAt:    formatEventTime(reservedAt),
	}
}

func reservationReadyEvent(reservationID, patronID string, readyAt time.Time) eventsv1.ReservationReady {
	return eventsv1.ReservationReady{
		CopyID:        "copy-1",
		ReservationID: reservationID,
		PatronID:      patronID,
		ReadyAt:       formatEventTime(readyAt),
	}
}

func reservationCancelledEvent(reservationID, patronID string, cancelledAt time.Time) eventsv1.ReservationCancelled {
	return eventsv1.ReservationCancelled{
		CopyID:        "copy-1",
		ReservationID: reservationID,
		PatronID:      patronID,
		CancelledAt:   formatEventTime(cancelledAt),
	}
}

func validReserveCmd(reservationID, patronID string, reservedAt time.Time) ReserveCopy {
	return ReserveCopy{
		CopyID:        "copy-1",
		ReservationID: reservationID,
		PatronID:      patronID,
		ReservedAt:    reservedAt,
	}
}

func validCancelCmd(reservationID, patronID string, cancelledAt time.Time) CancelReservation {
	return CancelReservation{
		CopyID:        "copy-1",
		ReservationID: reservationID,
		PatronID:      patronID,
		CancelledAt:   cancelledAt,
	}
}

// Rule 1: RegisterCopy requires non-empty copy_id, title, and isbn, plus non-zero registered_at.
func TestRule01_RegisterCopyValidation(t *testing.T) {
	t.Run("missing copy_id", func(t *testing.T) {
		cmd := validRegisterCmd()
		cmd.CopyID = ""
		newSpec(t).When("copy-1", cmd, DecideRegisterCopy).ThenErrorIs(ErrInvalidCopyDetails)
	})
	t.Run("missing title", func(t *testing.T) {
		cmd := validRegisterCmd()
		cmd.Title = " "
		newSpec(t).When("copy-1", cmd, DecideRegisterCopy).ThenErrorIs(ErrInvalidCopyDetails)
	})
	t.Run("missing isbn", func(t *testing.T) {
		cmd := validRegisterCmd()
		cmd.ISBN = ""
		newSpec(t).When("copy-1", cmd, DecideRegisterCopy).ThenErrorIs(ErrInvalidCopyDetails)
	})
	t.Run("zero registered_at", func(t *testing.T) {
		cmd := validRegisterCmd()
		cmd.RegisteredAt = time.Time{}
		newSpec(t).When("copy-1", cmd, DecideRegisterCopy).ThenErrorIs(ErrInvalidCopyDetails)
	})
}

// Rule 2: RegisterCopy succeeds only when no copy with copy_id exists yet.
func TestRule02_RegisterCopyAlreadyRegistered(t *testing.T) {
	newSpec(t).
		Given(registeredEvent()).
		When("copy-1", validRegisterCmd(), DecideRegisterCopy).
		ThenErrorIs(ErrCopyAlreadyRegistered)
}

// Rule 3: A registered copy starts in status available with no active loan and emits CopyRegistered.
func TestRule03_RegisterCopySuccess(t *testing.T) {
	want := registeredEvent()
	newSpec(t).
		When("copy-1", validRegisterCmd(), DecideRegisterCopy).
		Then(want).
		ThenState(func(state Copy) {
			if state.Status != CopyStatusAvailable {
				t.Fatalf("expected available status, got %q", state.Status)
			}
			if state.ActiveLoanID != "" {
				t.Fatalf("expected no active loan, got %q", state.ActiveLoanID)
			}
			if state.Title != "Dune" || state.ISBN != "9780441013593" {
				t.Fatalf("unexpected copy details: %+v", state)
			}
		})
}

// Rule 4: CheckoutCopy requires non-empty identifiers and non-zero timestamps.
func TestRule04_CheckoutCopyValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CheckoutCopy)
	}{
		{name: "missing copy_id", mutate: func(cmd *CheckoutCopy) { cmd.CopyID = "" }},
		{name: "missing loan_id", mutate: func(cmd *CheckoutCopy) { cmd.LoanID = "" }},
		{name: "missing patron_id", mutate: func(cmd *CheckoutCopy) { cmd.PatronID = "" }},
		{name: "zero checked_out_at", mutate: func(cmd *CheckoutCopy) { cmd.CheckedOutAt = time.Time{} }},
		{name: "zero due_at", mutate: func(cmd *CheckoutCopy) { cmd.DueAt = time.Time{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validCheckoutCmd()
			tc.mutate(&cmd)
			newSpec(t).
				Given(registeredEvent()).
				When("copy-1", cmd, DecideCheckoutCopy).
				ThenErrorIs(ErrInvalidCheckout)
		})
	}
}

// Rule 4: due_at must be strictly after checked_out_at and at most 30 days later.
func TestRule04_CheckoutCopyDurationBounds(t *testing.T) {
	t.Run("due_at equals checked_out_at", func(t *testing.T) {
		cmd := validCheckoutCmd()
		cmd.DueAt = cmd.CheckedOutAt
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideCheckoutCopy).
			ThenErrorIs(ErrInvalidLoanDuration)
	})
	t.Run("due_at before checked_out_at", func(t *testing.T) {
		cmd := validCheckoutCmd()
		cmd.DueAt = cmd.CheckedOutAt.Add(-time.Second)
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideCheckoutCopy).
			ThenErrorIs(ErrInvalidLoanDuration)
	})
	t.Run("exactly 720h succeeds", func(t *testing.T) {
		cmd := validCheckoutCmd()
		cmd.DueAt = cmd.CheckedOutAt.Add(720 * time.Hour)
		want := eventsv1.CopyCheckedOut{
			CopyID:       cmd.CopyID,
			LoanID:       cmd.LoanID,
			PatronID:     cmd.PatronID,
			CheckedOutAt: formatEventTime(cmd.CheckedOutAt),
			DueAt:        formatEventTime(cmd.DueAt),
		}
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideCheckoutCopy).
			Then(want)
	})
	t.Run("720h plus one second rejected", func(t *testing.T) {
		cmd := validCheckoutCmd()
		cmd.DueAt = cmd.CheckedOutAt.Add(720*time.Hour + time.Second)
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideCheckoutCopy).
			ThenErrorIs(ErrInvalidLoanDuration)
	})
}

// Rule 5: CheckoutCopy requires the copy to be registered.
func TestRule05_CheckoutCopyUnknownCopy(t *testing.T) {
	newSpec(t).
		When("copy-1", validCheckoutCmd(), DecideCheckoutCopy).
		ThenErrorIs(ErrCopyNotFound)
}

// Rule 6: CheckoutCopy allows available copies and reserved copies held for the caller.
func TestRule06_CheckoutCopyAlreadyCheckedOut(t *testing.T) {
	t.Run("checked out copy", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", validCheckoutCmd(), DecideCheckoutCopy).
			ThenErrorIs(ErrCopyAlreadyCheckedOut)
	})
	t.Run("reserved for another patron", func(t *testing.T) {
		reservedAt := testCheckedOutAt.Add(10 * time.Minute)
		returnedAt := testCheckedOutAt.Add(20 * time.Minute)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				eventsv1.LoanReturned{
					CopyID:     "copy-1",
					LoanID:     "loan-1",
					PatronID:   "patron-1",
					ReturnedAt: formatEventTime(returnedAt),
				},
				reservationReadyEvent("res-1", "patron-2", returnedAt),
			).
			When("copy-1", validCheckoutCmd(), DecideCheckoutCopy).
			ThenErrorIs(ErrCopyReservedByOther)
	})
	t.Run("reserved for caller succeeds and fulfills reservation", func(t *testing.T) {
		reservedAt := testCheckedOutAt.Add(10 * time.Minute)
		returnedAt := testCheckedOutAt.Add(20 * time.Minute)
		cmd := validCheckoutCmd()
		cmd.LoanID = "loan-2"
		cmd.PatronID = "patron-2"
		cmd.CheckedOutAt = returnedAt.Add(time.Minute)
		cmd.DueAt = cmd.CheckedOutAt.Add(48 * time.Hour)
		want := eventsv1.CopyCheckedOut{
			CopyID:       cmd.CopyID,
			LoanID:       cmd.LoanID,
			PatronID:     cmd.PatronID,
			CheckedOutAt: formatEventTime(cmd.CheckedOutAt),
			DueAt:        formatEventTime(cmd.DueAt),
		}
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-1", "patron-2", 1, reservedAt),
				eventsv1.LoanReturned{
					CopyID:     "copy-1",
					LoanID:     "loan-1",
					PatronID:   "patron-1",
					ReturnedAt: formatEventTime(returnedAt),
				},
				reservationReadyEvent("res-1", "patron-2", returnedAt),
			).
			When("copy-1", cmd, DecideCheckoutCopy).
			Then(want).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusCheckedOut || state.ActiveLoanID != "loan-2" {
					t.Fatalf("expected checked_out with loan-2, got %+v", state)
				}
				reservation := state.Reservations["res-1"]
				if reservation.Status != ReservationStatusFulfilled || !reservation.FulfilledAt.Equal(cmd.CheckedOutAt) {
					t.Fatalf("expected fulfilled reservation, got %+v", reservation)
				}
			})
	})
}

// Rule 7: A successful CheckoutCopy transitions to checked_out and records the active loan.
func TestRule07_CheckoutCopySuccess(t *testing.T) {
	want := checkedOutEvent()
	newSpec(t).
		Given(registeredEvent()).
		When("copy-1", validCheckoutCmd(), DecideCheckoutCopy).
		Then(want).
		ThenState(func(state Copy) {
			if state.Status != CopyStatusCheckedOut {
				t.Fatalf("expected checked_out status, got %q", state.Status)
			}
			if state.ActiveLoanID != "loan-1" {
				t.Fatalf("expected active loan-1, got %q", state.ActiveLoanID)
			}
			loan, ok := state.Loans["loan-1"]
			if !ok {
				t.Fatalf("expected loan-1 record, got %+v", state.Loans)
			}
			if loan.PatronID != "patron-1" || !loan.CheckedOutAt.Equal(testCheckedOutAt) || !loan.DueAt.Equal(testDueAt) {
				t.Fatalf("unexpected loan record: %+v", loan)
			}
		})
}

// Rule 8: ReturnCopy validation requires loan_id, copy_id, and returned_at.
func TestRule08_ReturnCopyValidation(t *testing.T) {
	t.Run("missing loan_id", func(t *testing.T) {
		cmd := validReturnCmd(testDueAt)
		cmd.LoanID = ""
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideReturnCopy).
			ThenErrorIs(ErrInvalidLoanID)
	})
	t.Run("missing copy_id", func(t *testing.T) {
		cmd := validReturnCmd(testDueAt)
		cmd.CopyID = ""
		newSpec(t).
			When("copy-1", cmd, DecideReturnCopy).
			ThenErrorIs(ErrInvalidReturn)
	})
	t.Run("zero returned_at", func(t *testing.T) {
		cmd := validReturnCmd(time.Time{})
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", cmd, DecideReturnCopy).
			ThenErrorIs(ErrInvalidReturn)
	})
}

// Rule 9: ReturnCopy requires the copy to be registered.
func TestRule09_ReturnCopyUnknownCopy(t *testing.T) {
	newSpec(t).
		When("copy-1", validReturnCmd(testDueAt), DecideReturnCopy).
		ThenErrorIs(ErrCopyNotFound)
}

// Rule 10: Returning an already returned loan_id is an idempotent no-op.
func TestRule10_ReturnCopyIdempotentNoop(t *testing.T) {
	returned := eventsv1.LoanReturned{
		CopyID:     "copy-1",
		LoanID:     "loan-1",
		PatronID:   "patron-1",
		ReturnedAt: formatEventTime(testDueAt),
		Overdue:    false,
	}
	newSpec(t).
		Given(registeredEvent(), checkedOutEvent(), returned).
		When("copy-1", validReturnCmd(testDueAt), DecideReturnCopy).
		ThenNoEvents().
		ThenState(func(state Copy) {
			if state.Status != CopyStatusAvailable || state.ActiveLoanID != "" {
				t.Fatalf("expected returned copy state, got %+v", state)
			}
			if !state.Loans["loan-1"].IsReturned() {
				t.Fatalf("expected loan-1 to stay returned")
			}
		})
}

// Rule 11: A loan_id that is neither active nor previously returned is refused.
func TestRule11_ReturnCopyLoanNotActive(t *testing.T) {
	t.Run("unknown loan id", func(t *testing.T) {
		cmd := validReturnCmd(testDueAt)
		cmd.LoanID = "loan-unknown"
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", cmd, DecideReturnCopy).
			ThenErrorIs(ErrLoanNotActive)
	})
	t.Run("copy has no active loan", func(t *testing.T) {
		newSpec(t).
			Given(registeredEvent()).
			When("copy-1", validReturnCmd(testDueAt), DecideReturnCopy).
			ThenErrorIs(ErrLoanNotActive)
	})
}

// Rule 12: returned_at strictly before checked_out_at is refused.
func TestRule12_ReturnCopyBeforeCheckout(t *testing.T) {
	newSpec(t).
		Given(registeredEvent(), checkedOutEvent()).
		When("copy-1", validReturnCmd(testCheckedOutAt.Add(-time.Nanosecond)), DecideReturnCopy).
		ThenErrorIs(ErrInvalidReturn)
}

// Rule 13: On-time return (returned_at <= due_at) emits only LoanReturned and frees the copy.
func TestRule13_ReturnCopyOnTime(t *testing.T) {
	t.Run("before due_at", func(t *testing.T) {
		returnedAt := testDueAt.Add(-time.Hour)
		want := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(returnedAt),
			Overdue:    false,
		}
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", validReturnCmd(returnedAt), DecideReturnCopy).
			Then(want).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusAvailable || state.ActiveLoanID != "" {
					t.Fatalf("expected available copy without active loan, got %+v", state)
				}
				if !state.Loans["loan-1"].IsReturned() {
					t.Fatalf("expected loan-1 marked returned")
				}
			})
	})
	t.Run("at due_at boundary is on time", func(t *testing.T) {
		want := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(testDueAt),
			Overdue:    false,
		}
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", validReturnCmd(testDueAt), DecideReturnCopy).
			Then(want).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusAvailable || state.ActiveLoanID != "" {
					t.Fatalf("expected available copy without active loan, got %+v", state)
				}
			})
	})
	t.Run("at checked_out_at boundary is allowed", func(t *testing.T) {
		want := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(testCheckedOutAt),
			Overdue:    false,
		}
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent()).
			When("copy-1", validReturnCmd(testCheckedOutAt), DecideReturnCopy).
			Then(want)
	})
	t.Run("waiting reservation becomes ready", func(t *testing.T) {
		reservedAt := testCheckedOutAt.Add(30 * time.Minute)
		returnedAt := testDueAt.Add(-time.Hour)
		wantReturned := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(returnedAt),
			Overdue:    false,
		}
		wantReady := reservationReadyEvent("res-1", "patron-2", returnedAt)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			When("copy-1", validReturnCmd(returnedAt), DecideReturnCopy).
			Then(wantReturned, wantReady).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusReserved || state.ActiveLoanID != "" {
					t.Fatalf("expected reserved copy without active loan, got %+v", state)
				}
				reservation := state.Reservations["res-1"]
				if reservation.Status != ReservationStatusReady || !reservation.ReadyAt.Equal(returnedAt) {
					t.Fatalf("expected ready reservation, got %+v", reservation)
				}
			})
	})
	t.Run("FIFO selects earliest reserved_at", func(t *testing.T) {
		base := testCheckedOutAt.Add(30 * time.Minute)
		returnedAt := testDueAt.Add(-time.Hour)
		wantReturned := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(returnedAt),
			Overdue:    false,
		}
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-1", "patron-2", 1, base),
				copyReservedEvent("res-2", "patron-3", 2, base.Add(-10*time.Minute)),
			).
			When("copy-1", validReturnCmd(returnedAt), DecideReturnCopy).
			Then(wantReturned, reservationReadyEvent("res-2", "patron-3", returnedAt)).
			ThenState(func(state Copy) {
				if state.Reservations["res-1"].Status != ReservationStatusWaiting {
					t.Fatalf("expected res-1 to remain waiting, got %+v", state.Reservations["res-1"])
				}
				if state.Reservations["res-2"].Status != ReservationStatusReady {
					t.Fatalf("expected res-2 to become ready, got %+v", state.Reservations["res-2"])
				}
			})
	})
	t.Run("FIFO ties break by reservation_id", func(t *testing.T) {
		reservedAt := testCheckedOutAt.Add(30 * time.Minute)
		returnedAt := testDueAt.Add(-time.Hour)
		wantReturned := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(returnedAt),
			Overdue:    false,
		}
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(),
				copyReservedEvent("res-b", "patron-2", 1, reservedAt),
				copyReservedEvent("res-a", "patron-3", 2, reservedAt),
			).
			When("copy-1", validReturnCmd(returnedAt), DecideReturnCopy).
			Then(wantReturned, reservationReadyEvent("res-a", "patron-3", returnedAt))
	})
}

// Rule 14: Overdue return computes ceiling days, assesses 150 cents per day, and emits both events.
func TestRule14_ReturnCopyOverdue(t *testing.T) {
	cases := []struct {
		name        string
		returnedAt  time.Time
		daysOverdue int64
		amountCents int64
	}{
		{name: "one nanosecond overdue is one day", returnedAt: testDueAt.Add(time.Nanosecond), daysOverdue: 1, amountCents: 150},
		{name: "exactly 24h overdue is one day", returnedAt: testDueAt.Add(24 * time.Hour), daysOverdue: 1, amountCents: 150},
		{name: "24h plus one nanosecond is two days", returnedAt: testDueAt.Add(24*time.Hour + time.Nanosecond), daysOverdue: 2, amountCents: 300},
		{name: "25h overdue rounds up to two days", returnedAt: testDueAt.Add(25 * time.Hour), daysOverdue: 2, amountCents: 300},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantReturned := eventsv1.LoanReturned{
				CopyID:     "copy-1",
				LoanID:     "loan-1",
				PatronID:   "patron-1",
				ReturnedAt: formatEventTime(tc.returnedAt),
				Overdue:    true,
			}
			wantFee := eventsv1.LateFeeAssessed{
				CopyID:      "copy-1",
				LoanID:      "loan-1",
				PatronID:    "patron-1",
				DaysOverdue: tc.daysOverdue,
				AmountCents: tc.amountCents,
				AssessedAt:  formatEventTime(tc.returnedAt),
			}
			newSpec(t).
				Given(registeredEvent(), checkedOutEvent()).
				When("copy-1", validReturnCmd(tc.returnedAt), DecideReturnCopy).
				Then(wantReturned, wantFee).
				ThenState(func(state Copy) {
					if state.Status != CopyStatusAvailable || state.ActiveLoanID != "" {
						t.Fatalf("expected available copy without active loan, got %+v", state)
					}
					if !state.Loans["loan-1"].IsReturned() {
						t.Fatalf("expected loan-1 marked returned")
					}
				})
		})
	}
	t.Run("overdue with waiting reservation orders LateFeeAssessed before ReservationReady", func(t *testing.T) {
		reservedAt := testCheckedOutAt.Add(30 * time.Minute)
		returnedAt := testDueAt.Add(5 * time.Hour)
		wantReturned := eventsv1.LoanReturned{
			CopyID:     "copy-1",
			LoanID:     "loan-1",
			PatronID:   "patron-1",
			ReturnedAt: formatEventTime(returnedAt),
			Overdue:    true,
		}
		wantFee := eventsv1.LateFeeAssessed{
			CopyID:      "copy-1",
			LoanID:      "loan-1",
			PatronID:    "patron-1",
			DaysOverdue: 1,
			AmountCents: 150,
			AssessedAt:  formatEventTime(returnedAt),
		}
		wantReady := reservationReadyEvent("res-1", "patron-2", returnedAt)
		newSpec(t).
			Given(registeredEvent(), checkedOutEvent(), copyReservedEvent("res-1", "patron-2", 1, reservedAt)).
			When("copy-1", validReturnCmd(returnedAt), DecideReturnCopy).
			Then(wantReturned, wantFee, wantReady).
			ThenState(func(state Copy) {
				if state.Status != CopyStatusReserved || state.ActiveLoanID != "" {
					t.Fatalf("expected reserved copy without active loan, got %+v", state)
				}
				reservation := state.Reservations["res-1"]
				if reservation.Status != ReservationStatusReady || !reservation.ReadyAt.Equal(returnedAt) {
					t.Fatalf("expected ready reservation, got %+v", reservation)
				}
			})
	})
}
