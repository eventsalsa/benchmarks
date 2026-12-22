package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func lateFeeSpec(t *testing.T) *spectest.Spec[domain.LateFee, domain.LateFeeEvent] {
	t.Helper()
	return spectest.For(t, domain.InitialLateFee, domain.EvolveLateFee)
}

func TestAssessLateFee_Rules20to23(t *testing.T) {
	spec := lateFeeSpec(t)
	feeID := "44444444-4444-4444-8444-444444444444"
	assessedAt := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	valid := domain.AssessLateFee{
		FeeID:       feeID,
		CopyID:      "11111111-1111-4111-8111-111111111111",
		PatronID:    "22222222-2222-4222-8222-222222222222",
		ReturnRef:   "return-late-1",
		DaysLate:    3,
		AmountCents: 150,
		AssessedAt:  assessedAt,
	}
	assessed := v1.LateFeeAssessed{
		FeeID:       valid.FeeID,
		CopyID:      valid.CopyID,
		PatronID:    valid.PatronID,
		ReturnRef:   valid.ReturnRef,
		DaysLate:    valid.DaysLate,
		AmountCents: valid.AmountCents,
		AssessedAt:  valid.AssessedAt,
	}

	// Rule 20: non-positive days_late is rejected with ErrInvalidDaysLate.
	zeroDays := valid
	zeroDays.DaysLate = 0
	spec.When(feeID, zeroDays, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidDaysLate)
	negativeDays := valid
	negativeDays.DaysLate = -2
	spec.When(feeID, negativeDays, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidDaysLate)

	// Rule 21: negative amount_cents is rejected with ErrInvalidLateFeeAmount.
	negativeAmount := valid
	negativeAmount.AmountCents = -1
	spec.When(feeID, negativeAmount, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFeeAmount)

	// Rule 22 validation ordering: invalid input is rejected before the existing-fee no-op check.
	spec.Given(assessed).When(feeID, zeroDays, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidDaysLate)

	// Rule 22: existing fee_id is an idempotent no-op.
	spec.Given(assessed).When(feeID, valid, domain.DecideAssessLateFee).ThenNoEvents()

	// Rule 23: AssessLateFee emits LateFeeAssessed and records the fee.
	spec.When(feeID, valid, domain.DecideAssessLateFee).
		Then(assessed).
		ThenState(func(state domain.LateFee) {
			if !state.IsRegistered() {
				t.Fatal("expected fee to be registered")
			}
			if state.FeeID != feeID || state.AmountCents != 150 || state.DaysLate != 3 {
				t.Fatalf("unexpected late fee state: %+v", state)
			}
			if !state.AssessedAt.Equal(assessedAt) {
				t.Fatalf("assessed_at = %s, want %s", state.AssessedAt, assessedAt)
			}
		})
}
