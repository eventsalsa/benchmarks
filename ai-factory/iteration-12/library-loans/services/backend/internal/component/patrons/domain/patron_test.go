package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

func TestPatronSpec(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	t.Run("register patron canonicalizes email", func(t *testing.T) {
		spec.Given().
			When("patron-1", domain.RegisterPatron{
				PatronID:     "patron-1",
				FullName:     " Ada Lovelace ",
				Email:        "  ADA@Example.COM ",
				Phone:        " 555-0100 ",
				Address:      " 10 Analytical Way ",
				RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			Then(events.PatronRegistered{
				PatronID: "patron-1",
				FullName: "Ada Lovelace",
				Email:    "ada@example.com",
				Phone:    "555-0100",
				Address:  "10 Analytical Way",
			})
	})

	for name, cmd := range map[string]domain.RegisterPatron{
		"empty full name": {PatronID: "p1", FullName: "", Email: "a@b.com", Phone: "123", Address: "addr", RegisteredAt: now},
		"bad email":       {PatronID: "p1", FullName: "Ada", Email: "not-an-email", Phone: "123", Address: "addr", RegisteredAt: now},
		"empty phone":     {PatronID: "p1", FullName: "Ada", Email: "a@b.com", Phone: "  ", Address: "addr", RegisteredAt: now},
		"empty address":   {PatronID: "p1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "", RegisteredAt: now},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			spec.Given().When("p1", cmd, domain.DecideRegisterPatron).
				ThenErrorIs(domain.ErrInvalidContactDetails)
		})
	}

	t.Run("update contact updates active patron", func(t *testing.T) {
		spec.Given(events.PatronRegistered{
			PatronID: "patron-1",
			FullName: "Ada",
			Email:    "ada@example.com",
			Phone:    "555-0100",
			Address:  "10 Way",
		}).When("patron-1", domain.UpdatePatronContact{
			PatronID: "patron-1",
			Email:    "ADA.NEW@Example.com",
			Phone:    "555-0199",
			Address:  "20 Way",
		}, domain.DecideUpdatePatronContact).Then(events.PatronContactUpdated{
			PatronID: "patron-1",
			Email:    "ada.new@example.com",
			Phone:    "555-0199",
			Address:  "20 Way",
		})
	})

	t.Run("update rejects missing or erased patron", func(t *testing.T) {
		spec.Given().When("missing", domain.UpdatePatronContact{
			PatronID: "missing", Email: "a@b.com", Phone: "123", Address: "addr",
		}, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(
			events.PatronRegistered{PatronID: "erased", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr"},
			events.PatronErased{PatronID: "erased"},
		).When("erased", domain.UpdatePatronContact{
			PatronID: "erased", Email: "a@b.com", Phone: "123", Address: "addr",
		}, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrPatronErased)
	})

	t.Run("erase patron is idempotent and rejects missing", func(t *testing.T) {
		spec.Given(events.PatronRegistered{
			PatronID: "patron-1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr",
		}).When("patron-1", domain.ErasePatron{PatronID: "patron-1", ErasedAt: now}, domain.DecideErasePatron).
			Then(events.PatronErased{PatronID: "patron-1"})

		spec.Given(
			events.PatronRegistered{PatronID: "patron-1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr"},
			events.PatronErased{PatronID: "patron-1"},
		).When("patron-1", domain.ErasePatron{PatronID: "patron-1", ErasedAt: now}, domain.DecideErasePatron).
			Then()

		spec.Given().When("missing", domain.ErasePatron{PatronID: "missing", ErasedAt: now}, domain.DecideErasePatron).
			ThenErrorIs(domain.ErrPatronNotFound)
	})

	t.Run("FineSuspensionPolicy threshold checks", func(t *testing.T) {
		if _, ok := domain.FineSuspensionPolicy(domain.LateFeeAssessedNotice{PatronID: "p1", TotalUnpaidCents: 999}); ok {
			t.Fatalf("expected no suspension at 999 cents")
		}
		cmd, ok := domain.FineSuspensionPolicy(domain.LateFeeAssessedNotice{PatronID: "p1", TotalUnpaidCents: 1000})
		if !ok || cmd.UnpaidCents != 1000 {
			t.Fatalf("expected suspension at 1000 cents, got ok=%v cmd=%#v", ok, cmd)
		}
		cmd, ok = domain.FineSuspensionPolicy(domain.LateFeeAssessedNotice{PatronID: "p1", TotalUnpaidCents: 1500})
		if !ok || cmd.UnpaidCents != 1500 {
			t.Fatalf("expected suspension at 1500 cents, got ok=%v cmd=%#v", ok, cmd)
		}
	})

	t.Run("suspend patron lifecycle and idempotency", func(t *testing.T) {
		spec.Given().When("missing", domain.SuspendPatron{PatronID: "missing", Reason: "unpaid", UnpaidCents: 1000}, domain.DecideSuspendPatron).
			ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(
			events.PatronRegistered{PatronID: "erased", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr"},
			events.PatronErased{PatronID: "erased"},
		).When("erased", domain.SuspendPatron{PatronID: "erased", Reason: "unpaid", UnpaidCents: 1000}, domain.DecideSuspendPatron).
			ThenErrorIs(domain.ErrPatronErased)

		spec.Given(events.PatronRegistered{
			PatronID: "p1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr",
		}).When("p1", domain.SuspendPatron{PatronID: "p1", Reason: "unpaid fines >= $10.00", UnpaidCents: 1200}, domain.DecideSuspendPatron).
			Then(events.PatronSuspended{PatronID: "p1", Reason: "unpaid fines >= $10.00", UnpaidCents: 1200})

		spec.Given(
			events.PatronRegistered{PatronID: "p1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr"},
			events.PatronSuspended{PatronID: "p1", Reason: "unpaid", UnpaidCents: 1200},
		).When("p1", domain.SuspendPatron{PatronID: "p1", Reason: "unpaid", UnpaidCents: 1500}, domain.DecideSuspendPatron).
			Then()
	})

	t.Run("lift patron suspension checks", func(t *testing.T) {
		spec.Given().When("missing", domain.LiftPatronSuspension{PatronID: "missing", LiftedBy: "manager", Reason: "ok"}, domain.DecideLiftPatronSuspension).
			ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(
			events.PatronRegistered{PatronID: "erased", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr"},
			events.PatronErased{PatronID: "erased"},
		).When("erased", domain.LiftPatronSuspension{PatronID: "erased", LiftedBy: "manager", Reason: "ok"}, domain.DecideLiftPatronSuspension).
			ThenErrorIs(domain.ErrPatronErased)

		spec.Given(events.PatronRegistered{
			PatronID: "p1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr",
		}).When("p1", domain.LiftPatronSuspension{PatronID: "p1", LiftedBy: "manager", Reason: "ok"}, domain.DecideLiftPatronSuspension).
			ThenErrorIs(domain.ErrPatronNotSuspended)

		spec.Given(
			events.PatronRegistered{PatronID: "p1", FullName: "Ada", Email: "a@b.com", Phone: "123", Address: "addr"},
			events.PatronSuspended{PatronID: "p1", Reason: "unpaid", UnpaidCents: 1000},
		).When("p1", domain.LiftPatronSuspension{PatronID: "p1", LiftedBy: "manager", Reason: "approved waiver"}, domain.DecideLiftPatronSuspension).
			Then(events.PatronSuspensionLifted{PatronID: "p1", LiftedBy: "manager", Reason: "approved waiver"})
	})
}
