package domain_test

import (
	"testing"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

func TestRule36_ReservationPolicy_DispatchesOfferNextReservation(t *testing.T) {
	t.Parallel()
	notice := domain.LoanReturnedNotice{
		CopyID:     copyID1,
		LoanID:     loanID1,
		PatronID:   patronID1,
		ReturnedAt: timeLater,
		DueAt:      timeDue1Day,
		LateDays:   0,
	}
	got := domain.EvaluateReservationPolicy(notice)
	want := []domain.OfferNextReservation{
		{CopyID: copyID1, LoanID: loanID1, CheckedAt: timeLater},
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRule40_ReservationClaimPolicy_DispatchesClaimReservation(t *testing.T) {
	t.Parallel()
	notice := domain.ReservationClaimRequestedNotice{
		CopyID:        copyID1,
		ReservationID: reservationID1,
		LoanID:        loanID1,
		PatronID:      patronID1,
		ClaimedAt:     timeLater,
	}
	got := domain.EvaluateReservationClaimPolicy(notice)
	want := []domain.ClaimReservation{
		{
			CopyID:        copyID1,
			ReservationID: reservationID1,
			LoanID:        loanID1,
			PatronID:      patronID1,
			ClaimedAt:     timeLater,
		},
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
