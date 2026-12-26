package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	events "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

func TestFineSpec(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialFine, domain.EvolveFine)

	t.Run("assess late fee 100 cents per day", func(t *testing.T) {
		spec.Given().
			When("fine-1", domain.AssessLateFee{FineID: "fine-1", LoanID: "loan-1", PatronID: "p1", OverdueDays: 3, AssessedAt: now}, domain.DecideAssessLateFee).
			Then(events.LateFeeAssessed{FineID: "fine-1", LoanID: "loan-1", PatronID: "p1", OverdueDays: 3, AmountCents: 300})

		spec.Given().
			When("fine-1", domain.AssessLateFee{FineID: "fine-1", LoanID: "loan-1", PatronID: "p1", OverdueDays: 0, AssessedAt: now}, domain.DecideAssessLateFee).
			ThenErrorIs(domain.ErrInvalidOverdueDays)
	})

	t.Run("pay fine transitions outstanding to paid and rejects double pay", func(t *testing.T) {
		spec.Given(events.LateFeeAssessed{
			FineID: "fine-1", LoanID: "loan-1", PatronID: "p1", OverdueDays: 2, AmountCents: 200,
		}).When("fine-1", domain.PayFine{FineID: "fine-1", PaidAt: now.Add(time.Hour)}, domain.DecidePayFine).
			Then(events.FinePaid{FineID: "fine-1"})

		spec.Given(
			events.LateFeeAssessed{FineID: "fine-1", LoanID: "loan-1", PatronID: "p1", OverdueDays: 2, AmountCents: 200},
			events.FinePaid{FineID: "fine-1"},
		).When("fine-1", domain.PayFine{FineID: "fine-1", PaidAt: now.Add(2 * time.Hour)}, domain.DecidePayFine).
			ThenErrorIs(domain.ErrFineAlreadyPaid)

		spec.Given().
			When("missing", domain.PayFine{FineID: "missing", PaidAt: now}, domain.DecidePayFine).
			ThenErrorIs(domain.ErrFineNotFound)
	})

	t.Run("LateFeePolicy triggers only when overdue_days > 0", func(t *testing.T) {
		if _, ok := domain.LateFeePolicy(domain.CopyReturnedNotice{FineID: "f1", LoanID: "l1", PatronID: "p1", OverdueDays: 0, AssessedAt: now}); ok {
			t.Fatalf("expected no late fee for overdue_days == 0")
		}
		if _, ok := domain.LateFeePolicy(domain.CopyReturnedNotice{FineID: "f1", LoanID: "l1", PatronID: "p1", OverdueDays: -2, AssessedAt: now}); ok {
			t.Fatalf("expected no late fee for overdue_days < 0")
		}
		cmd, ok := domain.LateFeePolicy(domain.CopyReturnedNotice{FineID: "f2", LoanID: "l2", PatronID: "p2", OverdueDays: 4, AssessedAt: now})
		if !ok || cmd.FineID != "f2" || cmd.OverdueDays != 4 {
			t.Fatalf("expected AssessLateFee for overdue_days == 4, got ok=%v cmd=%#v", ok, cmd)
		}
	})
}
