package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/billing/domain"
	events "github.com/example/library-loans/services/backend/internal/component/billing/domain/events/v1"
)

func TestFineLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialFine, domain.EvolveFine)

	assessed := events.LateFeeAssessed{
		FineID:      "f-1",
		LoanID:      "l-1",
		PatronID:    "p-1",
		CopyID:      "c-1",
		OverdueDays: 3,
		AmountCents: 450,
		Currency:    "USD",
		AssessedAt:  now,
	}

	// Rule 3: $1.50/day
	spec.Given().
		When("f-1", domain.AssessLateFee{
			FineID:      "f-1",
			LoanID:      "l-1",
			PatronID:    "p-1",
			CopyID:      "c-1",
			OverdueDays: 3,
			AssessedAt:  now,
		}, domain.DecideAssessLateFee).
		Then(assessed)

	// Rule 4: idempotent no-op for same loan_id
	spec.Given(assessed).
		When("f-1", domain.AssessLateFee{
			FineID:      "f-1",
			LoanID:      "l-1",
			PatronID:    "p-1",
			CopyID:      "c-1",
			OverdueDays: 3,
			AssessedAt:  now,
		}, domain.DecideAssessLateFee).
		ThenNoEvents()

	// Rule 5: pay unpaid fine, reject double pay and waive after pay
	paid := events.FinePaid{FineID: "f-1", PaidAt: now.Add(time.Minute)}
	spec.Given(assessed).
		When("f-1", domain.PayFine{FineID: "f-1", PaidAt: now.Add(time.Minute)}, domain.DecidePayFine).
		Then(paid)

	spec.Given(assessed, paid).
		When("f-1", domain.PayFine{FineID: "f-1", PaidAt: now.Add(2 * time.Minute)}, domain.DecidePayFine).
		ThenErrorIs(domain.ErrFineNotUnpaid)

	spec.Given(assessed, paid).
		When("f-1", domain.WaiveFine{FineID: "f-1", Reason: "courtesy", WaivedAt: now.Add(2 * time.Minute)}, domain.DecideWaiveFine).
		ThenErrorIs(domain.ErrFineNotUnpaid)

	// Rule 6: waive unpaid fine, reject blank reason and double waive
	spec.Given(assessed).
		When("f-1", domain.WaiveFine{FineID: "f-1", Reason: "  ", WaivedAt: now.Add(time.Minute)}, domain.DecideWaiveFine).
		ThenErrorIs(domain.ErrInvalidWaiverReason)

	waived := events.FineWaived{FineID: "f-1", Reason: "first offense", WaivedAt: now.Add(time.Minute)}
	spec.Given(assessed).
		When("f-1", domain.WaiveFine{FineID: "f-1", Reason: "first offense", WaivedAt: now.Add(time.Minute)}, domain.DecideWaiveFine).
		Then(waived)

	spec.Given(assessed, waived).
		When("f-1", domain.PayFine{FineID: "f-1", PaidAt: now.Add(2 * time.Minute)}, domain.DecidePayFine).
		ThenErrorIs(domain.ErrFineNotUnpaid)

	// Policy only fires when overdue_days > 0
	if cmd := domain.DecideLateFeePolicy(domain.LoanReturnedNotice{LoanID: "l-1", OverdueDays: 0, ReturnedAt: now}, "f-2"); cmd != nil {
		t.Fatalf("expected nil for on-time return, got %#v", cmd)
	}
	if cmd := domain.DecideLateFeePolicy(domain.LoanReturnedNotice{LoanID: "l-1", OverdueDays: 2, ReturnedAt: now}, "f-2"); cmd == nil || cmd.OverdueDays != 2 {
		t.Fatalf("expected AssessLateFee(2), got %#v", cmd)
	}
}
