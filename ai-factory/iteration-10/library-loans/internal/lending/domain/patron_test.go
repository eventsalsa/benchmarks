package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

func TestPatronSpec(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	later := now.Add(2 * time.Hour)
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	// Rule 1: Register valid patron normalizes email.
	spec.When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "  ADA@Example.COM ",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}, domain.DecideRegisterPatron).Then(eventsv1.PatronRegistered{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	})

	// Rule 1: Invalid patron input rejected.
	spec.When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "   ",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	spec.When("patron-1", domain.RegisterPatron{
		PatronID:     "   ",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	spec.When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "   ",
		RegisteredAt: now,
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	for _, badEmail := range []string{"not-an-email", "a@", "@b.com", "bad email@ex.com", "a@.com", "a@b."} {
		spec.When("patron-1", domain.RegisterPatron{
			PatronID:     "patron-1",
			FullName:     "Ada Lovelace",
			Email:        badEmail,
			Phone:        "+1-555-0100",
			RegisteredAt: now,
		}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)
	}

	// Rule 2: Re-register active patron with identical attributes is no-op; mismatch rejected.
	regEv := eventsv1.PatronRegistered{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}
	spec.Given(regEv).When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        " ADA@example.com ",
		Phone:        "+1-555-0100",
		RegisteredAt: later,
	}, domain.DecideRegisterPatron).ThenNoEvents()

	spec.Given(regEv).When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Different Name",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: later,
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	// Rule 1: Embedded NUL byte rejected.
	spec.When("patron-1", domain.RegisterPatron{
		PatronID:     "p\x00bad",
		FullName:     "Ada",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	// Rule 4: Update contact with invalid email or blank phone rejected.
	spec.Given(regEv).When("patron-1", domain.UpdatePatronContact{
		PatronID:  "patron-1",
		Email:     "bad email@ex.com",
		Phone:     "+1-555-0199",
		UpdatedAt: later,
	}, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrInvalidPatronInput)

	spec.Given(regEv).When("patron-1", domain.UpdatePatronContact{
		PatronID:  "patron-1",
		Email:     "ada@example.com",
		Phone:     "  ",
		UpdatedAt: later,
	}, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrInvalidPatronInput)

	// Rule 4: Update contact on unknown patron rejected.
	spec.When("patron-missing", domain.UpdatePatronContact{
		PatronID:  "patron-missing",
		Email:     "new@example.com",
		Phone:     "+1-555-0199",
		UpdatedAt: later,
	}, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrPatronNotFound)

	// Rule 4: Update contact succeeds and idempotent no-op on identical values.
	spec.Given(eventsv1.PatronRegistered{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}).When("patron-1", domain.UpdatePatronContact{
		PatronID:  "patron-1",
		Email:     "ada.new@example.com",
		Phone:     "+1-555-0199",
		UpdatedAt: later,
	}, domain.DecideUpdatePatronContact).Then(eventsv1.PatronContactUpdated{
		PatronID:  "patron-1",
		Email:     "ada.new@example.com",
		Phone:     "+1-555-0199",
		UpdatedAt: later,
	})

	spec.Given(eventsv1.PatronRegistered{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}).When("patron-1", domain.UpdatePatronContact{
		PatronID:  "patron-1",
		Email:     " ADA@example.com ",
		Phone:     "+1-555-0100",
		UpdatedAt: later,
	}, domain.DecideUpdatePatronContact).ThenNoEvents()

	// Rule 6: Erase unknown patron rejected.
	spec.When("patron-missing", domain.ErasePatron{
		PatronID: "patron-missing",
		ErasedAt: later,
	}, domain.DecideErasePatron).ThenErrorIs(domain.ErrPatronNotFound)

	// Rule 6: Erase active patron emits PatronErased and clears state.
	spec.Given(eventsv1.PatronRegistered{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: now,
	}).When("patron-1", domain.ErasePatron{
		PatronID: "patron-1",
		ErasedAt: later,
	}, domain.DecideErasePatron).Then(eventsv1.PatronErased{
		PatronID: "patron-1",
		ErasedAt: later,
	}).ThenState(func(s domain.PatronState) {
		if s.Status != domain.PatronStatusErased || s.Email != "" || s.Phone != "" {
			t.Fatalf("expected erased patron with cleared contact, got %+v", s)
		}
	})

	// Rule 4, 5, 6: After erasure, update rejected, re-register rejected, repeat erase is no-op.
	erasedHistory := []any{
		eventsv1.PatronRegistered{
			PatronID:     "patron-1",
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+1-555-0100",
			RegisteredAt: now,
		},
		eventsv1.PatronErased{
			PatronID: "patron-1",
			ErasedAt: later,
		},
	}
	spec.Given(erasedHistory...).When("patron-1", domain.UpdatePatronContact{
		PatronID:  "patron-1",
		Email:     "back@example.com",
		Phone:     "+1-555-0200",
		UpdatedAt: later.Add(time.Hour),
	}, domain.DecideUpdatePatronContact).ThenErrorIs(domain.ErrPatronErased)

	spec.Given(erasedHistory...).When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        "back@example.com",
		Phone:        "+1-555-0200",
		RegisteredAt: later.Add(time.Hour),
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrPatronKeyDestroyed)

	spec.Given(erasedHistory...).When("patron-1", domain.ErasePatron{
		PatronID: "patron-1",
		ErasedAt: later.Add(time.Hour),
	}, domain.DecideErasePatron).ThenNoEvents()

	// Rule 7: SuspendPatron & idempotency & rejections.
	spec.When("patron-missing", domain.SuspendPatron{
		PatronID:     "patron-missing",
		Reason:       domain.SuspensionReasonRepeatedLateFees,
		LateFeeCount: 2,
		SuspendedAt:  later,
	}, domain.DecideSuspendPatron).ThenErrorIs(domain.ErrPatronNotFound)

	spec.Given(erasedHistory...).When("patron-1", domain.SuspendPatron{
		PatronID:     "patron-1",
		Reason:       domain.SuspensionReasonRepeatedLateFees,
		LateFeeCount: 2,
		SuspendedAt:  later,
	}, domain.DecideSuspendPatron).ThenErrorIs(domain.ErrPatronErased)

	spec.Given(regEv).When("patron-1", domain.SuspendPatron{
		PatronID:     "patron-1",
		Reason:       "",
		LateFeeCount: 2,
		SuspendedAt:  later,
	}, domain.DecideSuspendPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	spec.Given(regEv).When("patron-1", domain.SuspendPatron{
		PatronID:     "patron-1",
		Reason:       domain.SuspensionReasonRepeatedLateFees,
		LateFeeCount: 0,
		SuspendedAt:  later,
	}, domain.DecideSuspendPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	suspEv := eventsv1.PatronSuspended{
		PatronID:     "patron-1",
		Reason:       domain.SuspensionReasonRepeatedLateFees,
		LateFeeCount: 2,
		SuspendedAt:  later,
	}
	spec.Given(regEv).When("patron-1", domain.SuspendPatron{
		PatronID:     "patron-1",
		Reason:       domain.SuspensionReasonRepeatedLateFees,
		LateFeeCount: 2,
		SuspendedAt:  later,
	}, domain.DecideSuspendPatron).Then(suspEv).ThenState(func(s domain.PatronState) {
		if s.Status != domain.PatronStatusSuspended || s.SuspensionReason != domain.SuspensionReasonRepeatedLateFees {
			t.Fatalf("expected suspended patron, got %+v", s)
		}
	})

	spec.Given(regEv, suspEv).When("patron-1", domain.SuspendPatron{
		PatronID:     "patron-1",
		Reason:       domain.SuspensionReasonRepeatedLateFees,
		LateFeeCount: 3,
		SuspendedAt:  later.Add(time.Hour),
	}, domain.DecideSuspendPatron).ThenNoEvents()

	// Rule 2: Re-registering a suspended patron with identical attributes is an idempotent no-op; mismatch rejected.
	spec.Given(regEv, suspEv).When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Ada Lovelace",
		Email:        " ADA@example.com ",
		Phone:        "+1-555-0100",
		RegisteredAt: later.Add(time.Hour),
	}, domain.DecideRegisterPatron).ThenNoEvents().ThenState(func(s domain.PatronState) {
		if s.Status != domain.PatronStatusSuspended {
			t.Fatalf("expected patron to remain suspended after idempotent re-register, got %+v", s)
		}
	})

	spec.Given(regEv, suspEv).When("patron-1", domain.RegisterPatron{
		PatronID:     "patron-1",
		FullName:     "Different Name",
		Email:        "ada@example.com",
		Phone:        "+1-555-0100",
		RegisteredAt: later.Add(time.Hour),
	}, domain.DecideRegisterPatron).ThenErrorIs(domain.ErrInvalidPatronInput)

	// Rule 4: UpdatePatronContact remains allowed while suspended.
	spec.Given(regEv, suspEv).When("patron-1", domain.UpdatePatronContact{
		PatronID:  "patron-1",
		Email:     "ada.susp@example.com",
		Phone:     "+1-555-0999",
		UpdatedAt: later.Add(time.Hour),
	}, domain.DecideUpdatePatronContact).Then(eventsv1.PatronContactUpdated{
		PatronID:  "patron-1",
		Email:     "ada.susp@example.com",
		Phone:     "+1-555-0999",
		UpdatedAt: later.Add(time.Hour),
	})

	// Rule 6: ErasePatron remains allowed while suspended.
	spec.Given(regEv, suspEv).When("patron-1", domain.ErasePatron{
		PatronID: "patron-1",
		ErasedAt: later.Add(time.Hour),
	}, domain.DecideErasePatron).Then(eventsv1.PatronErased{
		PatronID: "patron-1",
		ErasedAt: later.Add(time.Hour),
	})

	// Rule 8: LiftPatronSuspension & rejections.
	spec.When("patron-missing", domain.LiftPatronSuspension{
		PatronID: "patron-missing",
		LiftedAt: later,
	}, domain.DecideLiftPatronSuspension).ThenErrorIs(domain.ErrPatronNotFound)

	spec.Given(regEv).When("patron-1", domain.LiftPatronSuspension{
		PatronID: "patron-1",
		LiftedAt: later,
	}, domain.DecideLiftPatronSuspension).ThenErrorIs(domain.ErrPatronNotSuspended)

	spec.Given(erasedHistory...).When("patron-1", domain.LiftPatronSuspension{
		PatronID: "patron-1",
		LiftedAt: later,
	}, domain.DecideLiftPatronSuspension).ThenErrorIs(domain.ErrPatronErased)

	liftedAt := later.Add(2 * time.Hour)
	spec.Given(regEv, suspEv).When("patron-1", domain.LiftPatronSuspension{
		PatronID: "patron-1",
		LiftedAt: liftedAt,
	}, domain.DecideLiftPatronSuspension).Then(eventsv1.PatronSuspensionLifted{
		PatronID: "patron-1",
		LiftedAt: liftedAt,
	}).ThenState(func(s domain.PatronState) {
		if s.Status != domain.PatronStatusActive || s.SuspensionReason != "" || s.SuspendedAt != nil || s.SuspensionLiftedAt == nil {
			t.Fatalf("expected active patron with lifted timestamp, got %+v", s)
		}
	})

	// Rule 7 & 21: PatronStandingPolicy triggers only at >= 2 assessed late fees.
	evFee := eventsv1.LateFeeAssessed{LateFeeID: "f1", LoanID: "l1", PatronID: "patron-1", OverdueDays: 1, AmountCents: 50, AssessedAt: later}
	for _, below := range []int64{0, 1} {
		if cmds := domain.PatronStandingPolicy(evFee, below); len(cmds) != 0 {
			t.Fatalf("expected no suspension at count=%d, got %#v", below, cmds)
		}
	}
	for _, atOrAbove := range []int64{2, 3} {
		cmds := domain.PatronStandingPolicy(evFee, atOrAbove)
		if len(cmds) != 1 {
			t.Fatalf("expected 1 SuspendPatron command at count=%d, got %#v", atOrAbove, cmds)
		}
		sc, ok := cmds[0].(domain.SuspendPatron)
		if !ok {
			t.Fatalf("expected domain.SuspendPatron, got %T", cmds[0])
		}
		if sc.PatronID != "patron-1" || sc.Reason != domain.SuspensionReasonRepeatedLateFees || sc.LateFeeCount != atOrAbove || !sc.SuspendedAt.Equal(later) {
			t.Fatalf("unexpected SuspendPatron command at count=%d: %+v", atOrAbove, sc)
		}
	}
}
