package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const (
	reservationID1 = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	reservationID2 = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	reservationID3 = "99999999-9999-4999-8999-999999999999"

	timeLater = "2026-01-01T11:00:00Z"
)

func queueSpec(t *testing.T) *spectest.Spec[domain.ReservationQueueState, eventsv1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialReservationQueue, domain.EvolveQueue)
}

func placedEvent(reservationID, patronID string, position int64, at string) eventsv1.ReservationPlaced {
	return eventsv1.ReservationPlaced{
		CopyID:        copyID1,
		ReservationID: reservationID,
		PatronID:      patronID,
		Position:      position,
		PlacedAt:      at,
	}
}

func readyEvent(reservationID, patronID, at string) eventsv1.ReservationReady {
	return eventsv1.ReservationReady{
		CopyID:        copyID1,
		ReservationID: reservationID,
		PatronID:      patronID,
		ReadyAt:       at,
	}
}

func claimedEvent(reservationID, loanID, patronID, at string) eventsv1.ReservationClaimed {
	return eventsv1.ReservationClaimed{
		CopyID:        copyID1,
		ReservationID: reservationID,
		LoanID:        loanID,
		PatronID:      patronID,
		ClaimedAt:     at,
	}
}

func cancelledEvent(reservationID, patronID, at string) eventsv1.ReservationCancelled {
	return eventsv1.ReservationCancelled{
		CopyID:        copyID1,
		ReservationID: reservationID,
		PatronID:      patronID,
		CancelledAt:   at,
	}
}

func findQueueEntry(state domain.ReservationQueueState, reservationID string) (domain.ReservationQueueEntry, bool) {
	for _, entry := range state.Entries {
		if entry.ReservationID == reservationID {
			return entry, true
		}
	}
	return domain.ReservationQueueEntry{}, false
}

func TestRule29_ReserveCopy_InvalidIdentifiersAndTimestamp(t *testing.T) {
	t.Parallel()
	badCopy := domain.ReserveCopy{CopyID: "bad", ReservationID: reservationID1, PatronID: patronID1, PlacedAt: timeT0}
	queueSpec(t).When(copyID1, badCopy, domain.DecideReserveCopy).ThenErrorIs(domain.ErrInvalidCopyID)

	badReservation := domain.ReserveCopy{CopyID: copyID1, ReservationID: "", PatronID: patronID1, PlacedAt: timeT0}
	queueSpec(t).When(copyID1, badReservation, domain.DecideReserveCopy).ThenErrorIs(domain.ErrInvalidReservationID)

	badPatron := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: "bad", PlacedAt: timeT0}
	queueSpec(t).When(copyID1, badPatron, domain.DecideReserveCopy).ThenErrorIs(domain.ErrInvalidPatronID)

	badTime := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: "not-a-time"}
	queueSpec(t).When(copyID1, badTime, domain.DecideReserveCopy).ThenErrorIs(domain.ErrInvalidTimestamp)
}

func TestRule30_ReserveCopy_ActiveDuplicateIsNoop(t *testing.T) {
	t.Parallel()
	givenPlaced := placedEvent(reservationID1, patronID1, 1, timeT0)
	dupQueued := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: timeLater}
	queueSpec(t).Given(givenPlaced).When(copyID1, dupQueued, domain.DecideReserveCopy).
		ThenNoEvents().ThenState(func(state domain.ReservationQueueState) {
		if len(state.Entries) != 1 {
			t.Fatalf("entries = %+v, want 1", state.Entries)
		}
	})

	givenReady := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeDue1Day),
	}
	dupReady := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: timeLater}
	queueSpec(t).Given(givenReady...).When(copyID1, dupReady, domain.DecideReserveCopy).ThenNoEvents()
}

func TestRule31_ReserveCopy_ReservationConflictRejected(t *testing.T) {
	t.Parallel()
	placed := placedEvent(reservationID1, patronID1, 1, timeT0)

	diffPatron := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID2, PlacedAt: timeT0}
	queueSpec(t).Given(placed).When(copyID1, diffPatron, domain.DecideReserveCopy).
		ThenErrorIs(domain.ErrReservationConflict)

	cancelled := []eventsv1.Event{placed, cancelledEvent(reservationID1, patronID1, timeLater)}
	resubmitCancelled := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: timeLater}
	queueSpec(t).Given(cancelled...).When(copyID1, resubmitCancelled, domain.DecideReserveCopy).
		ThenErrorIs(domain.ErrReservationConflict)

	claimed := []eventsv1.Event{
		placed,
		readyEvent(reservationID1, patronID1, timeLater),
		claimedEvent(reservationID1, loanID1, patronID1, timeLater),
	}
	resubmitClaimed := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: timeLater}
	queueSpec(t).Given(claimed...).When(copyID1, resubmitClaimed, domain.DecideReserveCopy).
		ThenErrorIs(domain.ErrReservationConflict)
}

func TestRule32_ReserveCopy_PatronWithActiveReservationRejected(t *testing.T) {
	t.Parallel()
	givenQueued := placedEvent(reservationID1, patronID1, 1, timeT0)
	secondQueued := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID2, PatronID: patronID1, PlacedAt: timeLater}
	queueSpec(t).Given(givenQueued).When(copyID1, secondQueued, domain.DecideReserveCopy).
		ThenErrorIs(domain.ErrPatronAlreadyReserved)

	givenReady := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeLater),
	}
	secondReady := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID2, PatronID: patronID1, PlacedAt: timeLater}
	queueSpec(t).Given(givenReady...).When(copyID1, secondReady, domain.DecideReserveCopy).
		ThenErrorIs(domain.ErrPatronAlreadyReserved)
}

func TestRule33_ReserveCopy_AppendsFIFOWithOneBasedPosition(t *testing.T) {
	t.Parallel()
	first := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, PlacedAt: timeT0}
	queueSpec(t).When(copyID1, first, domain.DecideReserveCopy).Then(eventsv1.ReservationPlaced{
		CopyID:        copyID1,
		ReservationID: reservationID1,
		PatronID:      patronID1,
		Position:      1,
		PlacedAt:      timeT0,
	}).ThenState(func(state domain.ReservationQueueState) {
		entry, ok := findQueueEntry(state, reservationID1)
		if !ok || entry.Status != domain.ReservationStatusQueued || entry.Position != 1 || entry.PlacedAt != timeT0 {
			t.Fatalf("queue state after first place = %+v", state.Entries)
		}
	})

	second := domain.ReserveCopy{CopyID: copyID1, ReservationID: reservationID2, PatronID: patronID2, PlacedAt: timeLater}
	queueSpec(t).Given(placedEvent(reservationID1, patronID1, 1, timeT0)).
		When(copyID1, second, domain.DecideReserveCopy).Then(eventsv1.ReservationPlaced{
		CopyID:        copyID1,
		ReservationID: reservationID2,
		PatronID:      patronID2,
		Position:      2,
		PlacedAt:      timeLater,
	}).ThenState(func(state domain.ReservationQueueState) {
		if len(state.Entries) != 2 {
			t.Fatalf("entries = %+v, want 2", state.Entries)
		}
		entry, ok := findQueueEntry(state, reservationID2)
		if !ok || entry.Position != 2 || entry.Status != domain.ReservationStatusQueued {
			t.Fatalf("second entry = %+v ok=%v", entry, ok)
		}
	})
}

func TestRule34_CancelReservation_ValidationAndRejections(t *testing.T) {
	t.Parallel()
	given := placedEvent(reservationID1, patronID1, 1, timeT0)

	badCopy := domain.CancelReservation{CopyID: "bad", ReservationID: reservationID1, PatronID: patronID1, CancelledAt: timeLater}
	queueSpec(t).Given(given).When(copyID1, badCopy, domain.DecideCancelReservation).ThenErrorIs(domain.ErrInvalidCopyID)

	badReservation := domain.CancelReservation{CopyID: copyID1, ReservationID: "bad", PatronID: patronID1, CancelledAt: timeLater}
	queueSpec(t).Given(given).When(copyID1, badReservation, domain.DecideCancelReservation).ThenErrorIs(domain.ErrInvalidReservationID)

	badPatron := domain.CancelReservation{CopyID: copyID1, ReservationID: reservationID1, PatronID: "", CancelledAt: timeLater}
	queueSpec(t).Given(given).When(copyID1, badPatron, domain.DecideCancelReservation).ThenErrorIs(domain.ErrInvalidPatronID)

	badTime := domain.CancelReservation{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, CancelledAt: "bad"}
	queueSpec(t).Given(given).When(copyID1, badTime, domain.DecideCancelReservation).ThenErrorIs(domain.ErrInvalidTimestamp)

	missing := domain.CancelReservation{CopyID: copyID1, ReservationID: reservationID2, PatronID: patronID1, CancelledAt: timeLater}
	queueSpec(t).Given(given).When(copyID1, missing, domain.DecideCancelReservation).ThenErrorIs(domain.ErrReservationNotFound)

	wrongPatron := domain.CancelReservation{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID2, CancelledAt: timeLater}
	queueSpec(t).Given(given).When(copyID1, wrongPatron, domain.DecideCancelReservation).ThenErrorIs(domain.ErrWrongReservationPatron)

	claimed := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeLater),
		claimedEvent(reservationID1, loanID1, patronID1, timeLater),
	}
	cancelClaimed := domain.CancelReservation{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, CancelledAt: timeLater}
	queueSpec(t).Given(claimed...).When(copyID1, cancelClaimed, domain.DecideCancelReservation).
		ThenErrorIs(domain.ErrReservationAlreadyClaimed)
}

func TestRule35_CancelReservation_EmitsCancelledAndPreservesIdempotency(t *testing.T) {
	t.Parallel()
	cancel := domain.CancelReservation{CopyID: copyID1, ReservationID: reservationID1, PatronID: patronID1, CancelledAt: timeLater}
	queueSpec(t).Given(placedEvent(reservationID1, patronID1, 1, timeT0)).
		When(copyID1, cancel, domain.DecideCancelReservation).Then(eventsv1.ReservationCancelled{
		CopyID:        copyID1,
		ReservationID: reservationID1,
		PatronID:      patronID1,
		CancelledAt:   timeLater,
	}).ThenState(func(state domain.ReservationQueueState) {
		entry, ok := findQueueEntry(state, reservationID1)
		if !ok || entry.Status != domain.ReservationStatusCancelled || entry.CancelledAt != timeLater {
			t.Fatalf("cancelled entry = %+v ok=%v", entry, ok)
		}
	})

	readyGiven := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeDue1Day),
	}
	queueSpec(t).Given(readyGiven...).When(copyID1, cancel, domain.DecideCancelReservation).
		Then(eventsv1.ReservationCancelled{
			CopyID:        copyID1,
			ReservationID: reservationID1,
			PatronID:      patronID1,
			CancelledAt:   timeLater,
		})

	alreadyCancelled := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		cancelledEvent(reservationID1, patronID1, timeLater),
	}
	queueSpec(t).Given(alreadyCancelled...).When(copyID1, cancel, domain.DecideCancelReservation).ThenNoEvents()
}

func TestRule37_OfferNextReservation_PromotesEarliestQueuedOrEmitsEmpty(t *testing.T) {
	t.Parallel()
	badCopy := domain.OfferNextReservation{CopyID: "bad", LoanID: loanID1, CheckedAt: timeLater}
	queueSpec(t).When(copyID1, badCopy, domain.DecideOfferNextReservation).ThenErrorIs(domain.ErrInvalidCopyID)

	badLoan := domain.OfferNextReservation{CopyID: copyID1, LoanID: "bad", CheckedAt: timeLater}
	queueSpec(t).When(copyID1, badLoan, domain.DecideOfferNextReservation).ThenErrorIs(domain.ErrInvalidLoanID)

	badTime := domain.OfferNextReservation{CopyID: copyID1, LoanID: loanID1, CheckedAt: "bad"}
	queueSpec(t).When(copyID1, badTime, domain.DecideOfferNextReservation).ThenErrorIs(domain.ErrInvalidTimestamp)

	emptyCmd := domain.OfferNextReservation{CopyID: copyID1, LoanID: loanID1, CheckedAt: timeLater}
	queueSpec(t).When(copyID1, emptyCmd, domain.DecideOfferNextReservation).
		Then(eventsv1.ReservationQueueEmpty{
			CopyID:    copyID1,
			LoanID:    loanID1,
			CheckedAt: timeLater,
		})

	// Entries are an internal slice; position determines FIFO order.
	outOfOrder := []eventsv1.Event{
		placedEvent(reservationID2, patronID2, 2, timeT0),
		placedEvent(reservationID1, patronID1, 1, timeT0),
	}
	queueSpec(t).Given(outOfOrder...).When(copyID1, emptyCmd, domain.DecideOfferNextReservation).
		Then(eventsv1.ReservationReady{
			CopyID:        copyID1,
			ReservationID: reservationID1,
			PatronID:      patronID1,
			ReadyAt:       timeLater,
		}).ThenState(func(state domain.ReservationQueueState) {
		first, _ := findQueueEntry(state, reservationID1)
		second, _ := findQueueEntry(state, reservationID2)
		if first.Status != domain.ReservationStatusReady || first.ReadyAt != timeLater {
			t.Fatalf("first entry = %+v, want ready", first)
		}
		if second.Status != domain.ReservationStatusQueued {
			t.Fatalf("second entry = %+v, want still queued", second)
		}
	})

	alreadyReady := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeDue1Day),
		placedEvent(reservationID2, patronID2, 2, timeT0),
	}
	queueSpec(t).Given(alreadyReady...).When(copyID1, emptyCmd, domain.DecideOfferNextReservation).ThenNoEvents()

	cancelledOnly := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		cancelledEvent(reservationID1, patronID1, timeT0),
	}
	queueSpec(t).Given(cancelledOnly...).When(copyID1, emptyCmd, domain.DecideOfferNextReservation).
		Then(eventsv1.ReservationQueueEmpty{
			CopyID:    copyID1,
			LoanID:    loanID1,
			CheckedAt: timeLater,
		})
}

func TestRule41_ClaimReservation_TransitionsReadyAndIsIdempotent(t *testing.T) {
	t.Parallel()
	given := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeLater),
	}

	badCopy := domain.ClaimReservation{CopyID: "bad", ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, badCopy, domain.DecideClaimReservation).ThenErrorIs(domain.ErrInvalidCopyID)

	badReservation := domain.ClaimReservation{CopyID: copyID1, ReservationID: "", LoanID: loanID1, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, badReservation, domain.DecideClaimReservation).ThenErrorIs(domain.ErrInvalidReservationID)

	badLoan := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: "bad", PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, badLoan, domain.DecideClaimReservation).ThenErrorIs(domain.ErrInvalidLoanID)

	badPatron := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: "bad", ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, badPatron, domain.DecideClaimReservation).ThenErrorIs(domain.ErrInvalidPatronID)

	badTime := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID1, ClaimedAt: "bad"}
	queueSpec(t).Given(given...).When(copyID1, badTime, domain.DecideClaimReservation).ThenErrorIs(domain.ErrInvalidTimestamp)

	missing := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID2, LoanID: loanID1, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, missing, domain.DecideClaimReservation).ThenErrorIs(domain.ErrReservationNotFound)

	notReady := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(placedEvent(reservationID1, patronID1, 1, timeT0)).
		When(copyID1, notReady, domain.DecideClaimReservation).ThenErrorIs(domain.ErrReservationNotReady)

	wrongPatron := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID2, ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, wrongPatron, domain.DecideClaimReservation).
		ThenErrorIs(domain.ErrWrongReservationPatron)

	claim := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(given...).When(copyID1, claim, domain.DecideClaimReservation).
		Then(eventsv1.ReservationClaimed{
			CopyID:        copyID1,
			ReservationID: reservationID1,
			LoanID:        loanID1,
			PatronID:      patronID1,
			ClaimedAt:     timeLater,
		}).ThenState(func(state domain.ReservationQueueState) {
		entry, ok := findQueueEntry(state, reservationID1)
		if !ok || entry.Status != domain.ReservationStatusClaimed || entry.LoanID != loanID1 || entry.ClaimedAt != timeLater {
			t.Fatalf("claimed entry = %+v ok=%v", entry, ok)
		}
	})

	alreadyClaimed := []eventsv1.Event{
		placedEvent(reservationID1, patronID1, 1, timeT0),
		readyEvent(reservationID1, patronID1, timeLater),
		claimedEvent(reservationID1, loanID1, patronID1, timeLater),
	}
	reclaimSame := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(alreadyClaimed...).When(copyID1, reclaimSame, domain.DecideClaimReservation).ThenNoEvents()

	reclaimDiffLoan := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID2, PatronID: patronID1, ClaimedAt: timeLater}
	queueSpec(t).Given(alreadyClaimed...).When(copyID1, reclaimDiffLoan, domain.DecideClaimReservation).
		ThenErrorIs(domain.ErrReservationNotReady)

	reclaimDiffPatron := domain.ClaimReservation{CopyID: copyID1, ReservationID: reservationID1, LoanID: loanID1, PatronID: patronID2, ClaimedAt: timeLater}
	queueSpec(t).Given(alreadyClaimed...).When(copyID1, reclaimDiffPatron, domain.DecideClaimReservation).
		ThenErrorIs(domain.ErrWrongReservationPatron)
}
