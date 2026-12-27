package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

func strPtr(s string) *string { return &s }

func TestPatronDecider(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	// Rule 1, 2, 3: Register active patron with normalized lowercase email and trimmed optional fields.
	t.Run("register normalizes email and sets active", func(t *testing.T) {
		spec.Given().
			When("p-1", domain.RegisterPatron{
				PatronID:     "p-1",
				FullName:     "  Ada Lovelace ",
				Email:        "  ADA@Example.COM ",
				Phone:        strPtr(" 555-0100 "),
				Address:      strPtr(" 10 St James "),
				RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			Then(eventsv1.PatronRegistered{
				PatronID:     "p-1",
				FullName:     "Ada Lovelace",
				Email:        "ada@example.com",
				Phone:        strPtr("555-0100"),
				Address:      strPtr("10 St James"),
				RegisteredAt: now,
			}).
			ThenState(func(s domain.Patron) {
				if s.Status != domain.StatusActive || s.Email != "ada@example.com" {
					t.Fatalf("unexpected state: %+v", s)
				}
			})
	})

	t.Run("register rejects blank name email or optional fields", func(t *testing.T) {
		spec.Given().
			When("p-1", domain.RegisterPatron{
				PatronID:     "p-1",
				FullName:     "   ",
				Email:        "ada@example.com",
				RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			ThenErrorIs(domain.ErrInvalidPatronDetails)

		spec.Given().
			When("p-1", domain.RegisterPatron{
				PatronID:     "p-1",
				FullName:     "Ada",
				Email:        "   ",
				RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			ThenErrorIs(domain.ErrInvalidPatronDetails)

		spec.Given().
			When("p-1", domain.RegisterPatron{
				PatronID:     "p-1",
				FullName:     "Ada",
				Email:        "ada@example.com",
				Phone:        strPtr("   "),
				RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			ThenErrorIs(domain.ErrInvalidPatronDetails)

		spec.Given().
			When("p-1", domain.RegisterPatron{
				PatronID:     "p-1",
				FullName:     "Ada",
				Email:        "ada@example.com",
				Address:      strPtr("   "),
				RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			ThenErrorIs(domain.ErrInvalidPatronDetails)
	})

	t.Run("register rejects duplicate patron_id", func(t *testing.T) {
		spec.Given(eventsv1.PatronRegistered{
			PatronID: "p-1", FullName: "Ada", Email: "ada@example.com", RegisteredAt: now,
		}).
			When("p-1", domain.RegisterPatron{
				PatronID: "p-1", FullName: "Ada", Email: "ada2@example.com", RegisteredAt: now,
			}, domain.DecideRegisterPatron).
			ThenErrorIs(domain.ErrPatronAlreadyExists)
	})

	// Rule 6: Only active patrons may update contact or be suspended.
	registered := eventsv1.PatronRegistered{
		PatronID:     "p-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		RegisteredAt: now,
	}

	t.Run("update contact succeeds for active patron", func(t *testing.T) {
		t2 := now.Add(time.Hour)
		spec.Given(registered).
			When("p-1", domain.UpdatePatronContact{
				PatronID:  "p-1",
				FullName:  "Ada Byron",
				Email:     "BYRON@Example.COM",
				Phone:     strPtr("555-0200"),
				UpdatedAt: t2,
			}, domain.DecideUpdatePatronContact).
			Then(eventsv1.PatronContactUpdated{
				PatronID:  "p-1",
				FullName:  "Ada Byron",
				Email:     "byron@example.com",
				Phone:     strPtr("555-0200"),
				UpdatedAt: t2,
			})
	})

	t.Run("update contact rejects unknown suspended and erased", func(t *testing.T) {
		spec.Given().
			When("p-missing", domain.UpdatePatronContact{
				PatronID:  "p-missing",
				FullName:  "Ada",
				Email:     "ada@example.com",
				UpdatedAt: now,
			}, domain.DecideUpdatePatronContact).
			ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(registered, eventsv1.PatronSuspended{
			PatronID: "p-1", Reason: "unpaid fines", SuspendedAt: now.Add(time.Minute),
		}).
			When("p-1", domain.UpdatePatronContact{
				PatronID: "p-1", FullName: "Ada", Email: "new@example.com", UpdatedAt: now.Add(time.Hour),
			}, domain.DecideUpdatePatronContact).
			ThenErrorIs(domain.ErrPatronSuspended)

		spec.Given(registered, eventsv1.PatronDataErased{
			PatronID: "p-1", ErasedAt: now.Add(time.Minute),
		}).
			When("p-1", domain.UpdatePatronContact{
				PatronID: "p-1", FullName: "Ada", Email: "new@example.com", UpdatedAt: now.Add(time.Hour),
			}, domain.DecideUpdatePatronContact).
			ThenErrorIs(domain.ErrPatronErased)
	})

	// Rule 6 & 7: Suspend and Reinstate state machine.
	t.Run("suspend and reinstate transitions", func(t *testing.T) {
		suspended := eventsv1.PatronSuspended{PatronID: "p-1", Reason: "overdue", SuspendedAt: now.Add(time.Minute)}
		spec.Given(registered).
			When("p-1", domain.SuspendPatron{PatronID: "p-1", Reason: " overdue ", SuspendedAt: now.Add(time.Minute)}, domain.DecideSuspendPatron).
			Then(suspended)

		spec.Given(registered, suspended).
			When("p-1", domain.SuspendPatron{PatronID: "p-1", Reason: "again", SuspendedAt: now.Add(time.Hour)}, domain.DecideSuspendPatron).
			ThenErrorIs(domain.ErrPatronAlreadySuspended)

		spec.Given(registered).
			When("p-1", domain.ReinstatePatron{PatronID: "p-1", ReinstatedAt: now.Add(time.Hour)}, domain.DecideReinstatePatron).
			ThenErrorIs(domain.ErrPatronNotSuspended)

		spec.Given(registered, suspended).
			When("p-1", domain.ReinstatePatron{PatronID: "p-1", ReinstatedAt: now.Add(time.Hour)}, domain.DecideReinstatePatron).
			Then(eventsv1.PatronReinstated{PatronID: "p-1", ReinstatedAt: now.Add(time.Hour)})
	})

	// Rule 8 & 9: ErasePatronData transitions permanently and is idempotent on already-erased patron.
	t.Run("erase transitions clears contact and rejects subsequent mutations", func(t *testing.T) {
		erasedAt := now.Add(2 * time.Hour)
		erased := eventsv1.PatronDataErased{PatronID: "p-1", ErasedAt: erasedAt}

		spec.Given().
			When("p-missing", domain.ErasePatronData{PatronID: "p-missing", ErasedAt: erasedAt}, domain.DecideErasePatronData).
			ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(registered).
			When("p-1", domain.ErasePatronData{PatronID: "p-1", ErasedAt: erasedAt}, domain.DecideErasePatronData).
			Then(erased).
			ThenState(func(s domain.Patron) {
				if s.Status != domain.StatusErased || s.Email != "" || s.Phone != nil || s.Address != nil {
					t.Fatalf("unexpected erased state: %+v", s)
				}
			})

		spec.Given(registered, erased).
			When("p-1", domain.ErasePatronData{PatronID: "p-1", ErasedAt: erasedAt.Add(time.Minute)}, domain.DecideErasePatronData).
			Then(eventsv1.PatronDataErased{PatronID: "p-1", ErasedAt: erasedAt.Add(time.Minute)})

		spec.Given(registered, erased).
			When("p-1", domain.SuspendPatron{PatronID: "p-1", Reason: "x", SuspendedAt: erasedAt.Add(time.Minute)}, domain.DecideSuspendPatron).
			ThenErrorIs(domain.ErrPatronErased)

		spec.Given(registered, erased).
			When("p-1", domain.ReinstatePatron{PatronID: "p-1", ReinstatedAt: erasedAt.Add(time.Minute)}, domain.DecideReinstatePatron).
			ThenErrorIs(domain.ErrPatronErased)

		spec.Given(registered, erased).
			When("p-1", domain.OverrideSuspension{PatronID: "p-1", Reason: "approved", OverriddenBy: "mgr-1", OverriddenAt: erasedAt.Add(time.Minute)}, domain.DecideOverrideSuspension).
			ThenErrorIs(domain.ErrPatronErased)
	})

	t.Run("unpaid fines suspension policy threshold", func(t *testing.T) {
		if cmd := domain.UnpaidFinesSuspensionPolicy(domain.FineAssessedNotice{PatronID: "p-1", TotalUnpaidCents: 999, AssessedAt: now}); cmd != nil {
			t.Fatalf("expected nil below $10.00 threshold, got %+v", cmd)
		}
		for _, amt := range []int64{1000, 1200} {
			cmd := domain.UnpaidFinesSuspensionPolicy(domain.FineAssessedNotice{PatronID: "p-1", TotalUnpaidCents: amt, AssessedAt: now})
			if cmd == nil || cmd.PatronID != "p-1" || !cmd.SuspendedAt.Equal(now) {
				t.Fatalf("expected dispatch for %d cents, got %+v", amt, cmd)
			}
		}
	})

	t.Run("suspend patron for unpaid fines is idempotent when already suspended", func(t *testing.T) {
		erased := eventsv1.PatronDataErased{PatronID: "p-1", ErasedAt: now.Add(time.Minute)}
		autoSusp := eventsv1.PatronSuspended{
			PatronID:    "p-1",
			Reason:      domain.UnpaidFinesSuspensionReason,
			SuspendedAt: now.Add(time.Minute),
		}

		spec.Given().
			When("p-missing", domain.SuspendPatronForUnpaidFines{PatronID: "p-missing", SuspendedAt: now}, domain.DecideSuspendPatronForUnpaidFines).
			ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(registered, erased).
			When("p-1", domain.SuspendPatronForUnpaidFines{PatronID: "p-1", SuspendedAt: now.Add(2 * time.Minute)}, domain.DecideSuspendPatronForUnpaidFines).
			ThenErrorIs(domain.ErrPatronErased)

		spec.Given(registered).
			When("p-1", domain.SuspendPatronForUnpaidFines{PatronID: "p-1", SuspendedAt: now.Add(time.Minute)}, domain.DecideSuspendPatronForUnpaidFines).
			Then(autoSusp).
			ThenState(func(s domain.Patron) {
				if s.Status != domain.StatusSuspended || s.SuspensionReason != domain.UnpaidFinesSuspensionReason {
					t.Fatalf("unexpected suspended state: %+v", s)
				}
			})

		spec.Given(registered, autoSusp).
			When("p-1", domain.SuspendPatronForUnpaidFines{PatronID: "p-1", SuspendedAt: now.Add(2 * time.Minute)}, domain.DecideSuspendPatronForUnpaidFines).
			ThenNoEvents()
	})

	t.Run("override suspension transitions suspended to active and rejects invalid states", func(t *testing.T) {
		suspended := eventsv1.PatronSuspended{PatronID: "p-1", Reason: domain.UnpaidFinesSuspensionReason, SuspendedAt: now.Add(time.Minute)}
		overriddenAt := now.Add(2 * time.Hour)

		spec.Given().
			When("p-missing", domain.OverrideSuspension{PatronID: "p-missing", Reason: "ok", OverriddenBy: "mgr-1", OverriddenAt: overriddenAt}, domain.DecideOverrideSuspension).
			ThenErrorIs(domain.ErrPatronNotFound)

		spec.Given(registered).
			When("p-1", domain.OverrideSuspension{PatronID: "p-1", Reason: "ok", OverriddenBy: "mgr-1", OverriddenAt: overriddenAt}, domain.DecideOverrideSuspension).
			ThenErrorIs(domain.ErrPatronNotSuspended)

		spec.Given(registered, suspended).
			When("p-1", domain.OverrideSuspension{PatronID: "p-1", Reason: "   ", OverriddenBy: "mgr-1", OverriddenAt: overriddenAt}, domain.DecideOverrideSuspension).
			ThenErrorIs(domain.ErrInvalidOverrideReason)

		spec.Given(registered, suspended).
			When("p-1", domain.OverrideSuspension{PatronID: "p-1", Reason: "payment plan", OverriddenBy: "  ", OverriddenAt: overriddenAt}, domain.DecideOverrideSuspension).
			ThenErrorIs(domain.ErrInvalidOverrideReason)

		spec.Given(registered, suspended).
			When("p-1", domain.OverrideSuspension{PatronID: "p-1", Reason: " payment plan approved ", OverriddenBy: " mgr-42 ", OverriddenAt: overriddenAt}, domain.DecideOverrideSuspension).
			Then(eventsv1.SuspensionOverridden{
				PatronID:     "p-1",
				Reason:       "payment plan approved",
				OverriddenBy: "mgr-42",
				OverriddenAt: overriddenAt,
			}).
			ThenState(func(s domain.Patron) {
				if s.Status != domain.StatusActive || s.SuspensionReason != "" {
					t.Fatalf("expected active state with cleared reason, got %+v", s)
				}
				if s.LastOverrideReason == nil || *s.LastOverrideReason != "payment plan approved" {
					t.Fatalf("unexpected LastOverrideReason: %v", s.LastOverrideReason)
				}
				if s.LastOverriddenBy == nil || *s.LastOverriddenBy != "mgr-42" {
					t.Fatalf("unexpected LastOverriddenBy: %v", s.LastOverriddenBy)
				}
				if s.LastOverriddenAt == nil || !s.LastOverriddenAt.Equal(overriddenAt) {
					t.Fatalf("unexpected LastOverriddenAt: %v", s.LastOverriddenAt)
				}
			})
	})
}
