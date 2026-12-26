package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

func TestPatronLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	registered := eventsv1.PatronRegistered{
		PatronID:     "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.org",
		Phone:        "555-0100",
		Address:      "12 Analytical Way",
		RegisteredAt: now,
	}
	erased := eventsv1.PatronErased{PatronID: "p-1", ErasedAt: now}

	t.Run("register success", func(t *testing.T) {
		spectest.For(t, domain.InitialPatron, domain.EvolvePatron).
			Given().
			When("p-1", struct{}{}, func(s domain.Patron, _ struct{}) ([]domain.Event, error) {
				return domain.Register(s, "Ada Lovelace", "ada@example.org", "555-0100", "12 Analytical Way", now)
			}).
			Then(registered)
	})

	t.Run("register invalid email rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatron, domain.EvolvePatron).
			Given().
			When("p-1", struct{}{}, func(s domain.Patron, _ struct{}) ([]domain.Event, error) {
				return domain.Register(s, "Ada", "not-an-email", "", "", now)
			}).
			ThenErrorIs(domain.ErrInvalidPatron)
	})

	t.Run("update after erasure rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatron, domain.EvolvePatron).
			Given(registered, erased).
			When("p-1", struct{}{}, func(s domain.Patron, _ struct{}) ([]domain.Event, error) {
				return domain.UpdateContact(s, "new@example.org", "", "", now)
			}).
			ThenErrorIs(domain.ErrPatronErased)
	})

	t.Run("suspend and reactivate", func(t *testing.T) {
		spectest.For(t, domain.InitialPatron, domain.EvolvePatron).
			Given(registered).
			When("p-1", struct{}{}, func(s domain.Patron, _ struct{}) ([]domain.Event, error) {
				return domain.Suspend(s, "lost card", now)
			}).
			Then(eventsv1.PatronSuspended{
				PatronID:    "p-1",
				Reason:      "lost card",
				SuspendedAt: now,
			})
	})

	t.Run("double erase rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatron, domain.EvolvePatron).
			Given(registered, erased).
			When("p-1", struct{}{}, func(s domain.Patron, _ struct{}) ([]domain.Event, error) {
				return domain.Erase(s, now)
			}).
			ThenErrorIs(domain.ErrAlreadyErased)
	})
}
