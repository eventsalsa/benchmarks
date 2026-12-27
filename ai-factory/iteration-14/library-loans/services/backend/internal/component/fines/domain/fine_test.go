package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

func TestFineDecider(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialFine, domain.EvolveFine)

	assessed := eventsv1.LateFeeAssessed{
		FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
		OverdueDays: 3, AmountCents: 300, Currency: "USD", AssessedAt: now,
	}

	t.Run("late fee policy charges $1/day only when overdue", func(t *testing.T) {
		if cmd := domain.LateFeePolicy(domain.CopyReturnedNotice{FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", OverdueDays: 0, ReturnedAt: now}); cmd != nil {
			t.Fatalf("expected nil for on-time return, got %+v", cmd)
		}
		cmd := domain.LateFeePolicy(domain.CopyReturnedNotice{FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1", OverdueDays: 4, ReturnedAt: now})
		if cmd == nil || cmd.AmountCents != 400 || cmd.Currency != "USD" {
			t.Fatalf("unexpected late fee command: %+v", cmd)
		}
	})

	t.Run("assess late fee validates and is idempotent", func(t *testing.T) {
		spec.Given().
			When("f-1", domain.AssessLateFee{
				FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				OverdueDays: 0, AmountCents: 0, Currency: "USD", AssessedAt: now,
			}, domain.DecideAssessLateFee).
			ThenErrorIs(domain.ErrInvalidLateFee)

		spec.Given().
			When("f-1", domain.AssessLateFee{
				FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				OverdueDays: 3, AmountCents: 300, Currency: "", AssessedAt: now,
			}, domain.DecideAssessLateFee).
			ThenErrorIs(domain.ErrInvalidLateFee)

		spec.Given().
			When("f-1", domain.AssessLateFee{
				FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				OverdueDays: 3, AmountCents: 300, Currency: "USD", AssessedAt: now,
			}, domain.DecideAssessLateFee).
			Then(assessed)

		spec.Given(assessed).
			When("f-1", domain.AssessLateFee{
				FineID: "f-1", LoanID: "l-1", PatronID: "p-1", CopyID: "c-1",
				OverdueDays: 3, AmountCents: 300, Currency: "USD", AssessedAt: now,
			}, domain.DecideAssessLateFee).
			ThenNoEvents()
	})

	t.Run("pay and waive rules", func(t *testing.T) {
		paid := eventsv1.FinePaid{FineID: "f-1", PatronID: "p-1", PaidAt: now.Add(time.Hour)}

		spec.Given().
			When("f-missing", domain.PayFine{FineID: "f-missing", PaidAt: now}, domain.DecidePayFine).
			ThenErrorIs(domain.ErrFineNotFound)

		spec.Given(assessed).
			When("f-1", domain.PayFine{FineID: "f-1", PaidAt: now.Add(time.Hour)}, domain.DecidePayFine).
			Then(paid)

		spec.Given(assessed, paid).
			When("f-1", domain.PayFine{FineID: "f-1", PaidAt: now.Add(2 * time.Hour)}, domain.DecidePayFine).
			ThenErrorIs(domain.ErrFineNotOpen)

		spec.Given(assessed, paid).
			When("f-1", domain.WaiveFine{FineID: "f-1", Reason: "courtesy", WaivedAt: now.Add(2 * time.Hour)}, domain.DecideWaiveFine).
			ThenErrorIs(domain.ErrFineNotOpen)

		spec.Given(assessed).
			When("f-1", domain.WaiveFine{FineID: "f-1", Reason: "  ", WaivedAt: now.Add(time.Hour)}, domain.DecideWaiveFine).
			ThenErrorIs(domain.ErrInvalidLateFee)

		spec.Given(assessed).
			When("f-1", domain.WaiveFine{FineID: "f-1", Reason: " librarian courtesy ", WaivedAt: now.Add(time.Hour)}, domain.DecideWaiveFine).
			Then(eventsv1.FineWaived{FineID: "f-1", PatronID: "p-1", Reason: "librarian courtesy", WaivedAt: now.Add(time.Hour)})
	})
}
