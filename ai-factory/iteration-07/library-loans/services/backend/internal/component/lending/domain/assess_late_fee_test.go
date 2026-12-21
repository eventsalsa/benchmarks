package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const assessedAt = "2026-01-10T00:00:00Z"

func patronSpec(t *testing.T) *spectest.Spec[domain.PatronAccountState, eventsv1.Event] {
	t.Helper()
	return spectest.For(t, domain.InitialPatronAccount, domain.EvolvePatronAccount)
}

func validAssess(loanID string) domain.AssessLateFee {
	return domain.AssessLateFee{
		PatronID:   patronID1,
		LoanID:     loanID,
		CopyID:     copyID1,
		LateDays:   2,
		FeeCents:   100,
		AssessedAt: assessedAt,
	}
}

func TestRule22_AssessLateFee_InvalidIdentifiersRejected(t *testing.T) {
	t.Parallel()
	badPatron := validAssess(loanID1)
	badPatron.PatronID = "nope"
	patronSpec(t).When(patronID1, badPatron, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidPatronID)

	badLoan := validAssess("")
	patronSpec(t).When(patronID1, badLoan, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLoanID)

	badCopy := validAssess(loanID1)
	badCopy.CopyID = "bad-copy"
	patronSpec(t).When(patronID1, badCopy, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidCopyID)
}

func TestRule22_AssessLateFee_InvalidLateDaysAndFeeBounds(t *testing.T) {
	t.Parallel()
	for _, lateDays := range []int64{-1, 0} {
		cmd := validAssess(loanID1)
		cmd.LateDays = lateDays
		patronSpec(t).When(patronID1, cmd, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateDays)
	}
	for _, fee := range []int64{-10, 0, 2501, 5000} {
		cmd := validAssess(loanID1)
		cmd.FeeCents = fee
		patronSpec(t).When(patronID1, cmd, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidFeeAmount)
	}
	validFees := []int64{1, 50, 2500}
	for _, fee := range validFees {
		cmd := validAssess(loanID1)
		cmd.LateDays = 1
		cmd.FeeCents = fee
		patronSpec(t).When(patronID1, cmd, domain.DecideAssessLateFee).Then(eventsv1.LateFeeAssessed{
			PatronID:   patronID1,
			LoanID:     loanID1,
			CopyID:     copyID1,
			LateDays:   1,
			FeeCents:   fee,
			AssessedAt: assessedAt,
		})
	}
}

func TestRule23_AssessLateFee_EmitsLateFeeAssessedAndIncrementsBalance(t *testing.T) {
	t.Parallel()
	patronSpec(t).When(patronID1, validAssess(loanID1), domain.DecideAssessLateFee).Then(eventsv1.LateFeeAssessed{
		PatronID:   patronID1,
		LoanID:     loanID1,
		CopyID:     copyID1,
		LateDays:   2,
		FeeCents:   100,
		AssessedAt: assessedAt,
	}).ThenState(func(state domain.PatronAccountState) {
		if state.BalanceCents != 100 {
			t.Fatalf("balance = %d, want 100", state.BalanceCents)
		}
		if state.AssessedLoans[loanID1] != 100 {
			t.Fatalf("assessed loans = %+v, want loan %s recorded", state.AssessedLoans, loanID1)
		}
	})

	first := eventsv1.LateFeeAssessed{
		PatronID:   patronID1,
		LoanID:     loanID1,
		CopyID:     copyID1,
		LateDays:   2,
		FeeCents:   100,
		AssessedAt: assessedAt,
	}
	second := validAssess(loanID2)
	patronSpec(t).Given(first).When(patronID1, second, domain.DecideAssessLateFee).Then(eventsv1.LateFeeAssessed{
		PatronID:   patronID1,
		LoanID:     loanID2,
		CopyID:     copyID1,
		LateDays:   2,
		FeeCents:   100,
		AssessedAt: assessedAt,
	}).ThenState(func(state domain.PatronAccountState) {
		if state.BalanceCents != 200 {
			t.Fatalf("balance = %d, want 200", state.BalanceCents)
		}
	})
}

func TestRule24_AssessLateFee_ReassessingSameLoanIsNoop(t *testing.T) {
	t.Parallel()
	given := eventsv1.LateFeeAssessed{
		PatronID:   patronID1,
		LoanID:     loanID1,
		CopyID:     copyID1,
		LateDays:   2,
		FeeCents:   100,
		AssessedAt: assessedAt,
	}
	cmd := validAssess(loanID1)
	cmd.FeeCents = 999
	patronSpec(t).Given(given).When(patronID1, cmd, domain.DecideAssessLateFee).ThenNoEvents().ThenState(func(state domain.PatronAccountState) {
		if state.BalanceCents != 100 {
			t.Fatalf("balance = %d, want unchanged 100", state.BalanceCents)
		}
	})
}
