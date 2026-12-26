package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

func TestFineLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	assessed := eventsv1.LateFeeAssessed{
		FineID:      "f-1",
		LoanID:      "l-1",
		PatronID:    "p-1",
		DaysOverdue: 3,
		AmountCents: 300,
		Currency:    "USD",
		AssessedAt:  now,
	}

	t.Run("assess late fee", func(t *testing.T) {
		spectest.For(t, domain.InitialFine, domain.EvolveFine).
			Given().
			When("f-1", struct{}{}, func(s domain.Fine, _ struct{}) ([]domain.Event, error) {
				return domain.AssessLateFee(s, "l-1", "p-1", 3, 300, "USD", now)
			}).
			Then(assessed)
	})

	t.Run("pay already paid rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialFine, domain.EvolveFine).
			Given(assessed, eventsv1.FinePaid{FineID: "f-1", PaidAt: now}).
			When("f-1", struct{}{}, func(s domain.Fine, _ struct{}) ([]domain.Event, error) {
				return domain.Pay(s, now)
			}).
			ThenErrorIs(domain.ErrFineNotUnpaid)
	})

	t.Run("waive already waived rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialFine, domain.EvolveFine).
			Given(assessed, eventsv1.FineWaived{FineID: "f-1", Reason: "goodwill", WaivedAt: now}).
			When("f-1", struct{}{}, func(s domain.Fine, _ struct{}) ([]domain.Event, error) {
				return domain.Waive(s, "again", now)
			}).
			ThenErrorIs(domain.ErrFineNotUnpaid)
	})
}
