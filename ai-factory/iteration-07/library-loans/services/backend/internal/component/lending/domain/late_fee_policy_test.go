package domain_test

import (
	"testing"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

func TestRule20_LateFeePolicy_ZeroOrNegativeLateDaysEmitsNoCommands(t *testing.T) {
	t.Parallel()
	for _, lateDays := range []int64{-3, 0} {
		notice := domain.LateReturnRecordedNotice{
			CopyID:     copyID1,
			LoanID:     loanID1,
			PatronID:   patronID1,
			LateDays:   lateDays,
			ReturnedAt: timeT0,
		}
		got := domain.EvaluateLateFeePolicy(notice, assessedAt)
		if len(got) != 0 {
			t.Fatalf("late_days=%d produced %+v, want zero commands", lateDays, got)
		}
	}
}

func TestRule21_LateFeePolicy_ComputesCappedFeeAndDispatchesAssessLateFee(t *testing.T) {
	t.Parallel()
	cases := []struct {
		lateDays int64
		fee      int64
	}{
		{1, 50},
		{2, 100},
		{49, 2450},
		{50, 2500},
		{51, 2500},
		{100, 2500},
		{1000, 2500},
	}
	for _, tc := range cases {
		notice := domain.LateReturnRecordedNotice{
			CopyID:     copyID1,
			LoanID:     loanID1,
			PatronID:   patronID1,
			LateDays:   tc.lateDays,
			ReturnedAt: timeT0,
		}
		got := domain.EvaluateLateFeePolicy(notice, assessedAt)
		want := []domain.AssessLateFee{{
			PatronID:   patronID1,
			LoanID:     loanID1,
			CopyID:     copyID1,
			LateDays:   tc.lateDays,
			FeeCents:   tc.fee,
			AssessedAt: assessedAt,
		}}
		if len(got) != 1 || got[0] != want[0] {
			t.Fatalf("late_days=%d got %+v, want %+v", tc.lateDays, got, want)
		}
	}
}
