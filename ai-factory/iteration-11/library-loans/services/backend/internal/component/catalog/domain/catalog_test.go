package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

func TestCatalogCopyTransitions(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	added := eventsv1.CopyAdded{CopyID: "c-1", BookID: "b-1", Barcode: "BC-001", AddedAt: now}
	checkedOut := eventsv1.CopyCheckedOut{CopyID: "c-1", LoanID: "l-1", CheckedOutAt: now}

	t.Run("quarantine on damaged return", func(t *testing.T) {
		spectest.For(t, domain.InitialCopy, domain.EvolveCopy).
			Given(added, checkedOut).
			When("c-1", struct{}{}, func(s domain.Copy, _ struct{}) ([]domain.Event, error) {
				return domain.Quarantine(s, "l-1", "returned_damaged", now)
			}).
			Then(eventsv1.CopyQuarantined{
				CopyID:        "c-1",
				LoanID:        "l-1",
				Reason:        "returned_damaged",
				QuarantinedAt: now,
			})
	})

	t.Run("release requires quarantine", func(t *testing.T) {
		spectest.For(t, domain.InitialCopy, domain.EvolveCopy).
			Given(added).
			When("c-1", struct{}{}, func(s domain.Copy, _ struct{}) ([]domain.Event, error) {
				return domain.ReleaseFromQuarantine(s, now)
			}).
			ThenErrorIs(domain.ErrCopyNotQuarantined)
	})

	t.Run("retire checked out copy rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialCopy, domain.EvolveCopy).
			Given(added, checkedOut).
			When("c-1", struct{}{}, func(s domain.Copy, _ struct{}) ([]domain.Event, error) {
				return domain.Retire(s, "worn out", now)
			}).
			ThenErrorIs(domain.ErrCopyCheckedOut)
	})
}
