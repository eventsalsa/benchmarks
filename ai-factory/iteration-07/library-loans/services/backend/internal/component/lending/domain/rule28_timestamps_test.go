package domain_test

import (
	"testing"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestRule28_RegisterCopy_RegisteredAtValidation(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"", "not-a-timestamp", "2026-01-01", "2026-01-01T10:00:00"} {
		cmd := domain.RegisterCopy{CopyID: copyID1, ISBN: "9780306406157", Title: "Dune", RegisteredAt: bad}
		copySpec(t).When(copyID1, cmd, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidTimestamp)
	}
	valid := domain.RegisterCopy{
		CopyID:       copyID1,
		ISBN:         "9780306406157",
		Title:        "Dune",
		RegisteredAt: "2026-01-01T10:00:00.123456789Z",
	}
	copySpec(t).When(copyID1, valid, domain.DecideRegisterCopy).Then(eventsv1.CopyRegistered{
		CopyID:       copyID1,
		ISBN:         "9780306406157",
		Title:        "Dune",
		RegisteredAt: "2026-01-01T10:00:00.123456789Z",
	})
}

func TestRule28_AllCommandTimestampsValidated(t *testing.T) {
	t.Parallel()
	checkout := domain.CheckoutCopy{
		CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, LoanDays: 7, CheckedOutAt: "bad",
	}
	copySpec(t).Given(registeredCopy()).When(copyID1, checkout, decideCheckout).
		ThenErrorIs(domain.ErrInvalidTimestamp)

	returned := domain.ReturnCopy{CopyID: copyID1, LoanID: loanID1, PatronID: patronID1, ReturnedAt: "bad"}
	returnGiven := []eventsv1.Event{registeredCopy(), checkedOutCopy(loanID1, patronID1, timeT0, timeDue1Day)}
	copySpec(t).Given(returnGiven...).When(copyID1, returned, domain.DecideReturnCopy).
		ThenErrorIs(domain.ErrInvalidTimestamp)

	reserve := domain.ReserveCopy{
		CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: "bad",
	}
	queueSpec(t).When(copyID1, reserve, domain.DecideReserveCopy).
		ThenErrorIs(domain.ErrInvalidTimestamp)

	cancel := domain.CancelReservation{
		CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, CancelledAt: "bad",
	}
	queueSpec(t).Given(placedEvent(reservationID1, patronID1, 1, timeT0)).
		When(copyID1, cancel, domain.DecideCancelReservation).
		ThenErrorIs(domain.ErrInvalidTimestamp)

	offer := domain.OfferNextReservation{CopyID: copyID1, LoanID: loanID1, CheckedAt: "bad"}
	queueSpec(t).When(copyID1, offer, domain.DecideOfferNextReservation).
		ThenErrorIs(domain.ErrInvalidTimestamp)

	claim := domain.ClaimReservation{
		CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID1, ClaimedAt: "bad",
	}
	readyGiven := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeLater),
	}
	queueSpec(t).Given(readyGiven...).When(copyID1, claim, domain.DecideClaimReservation).
		ThenErrorIs(domain.ErrInvalidTimestamp)
}
