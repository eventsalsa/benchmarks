package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func TestLoanLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialLoan, domain.EvolveLoan)

	// Rule 2: default loan duration is 14 days
	checkedOut := events.LoanCheckedOut{
		LoanID:       "l-1",
		PatronID:     "p-1",
		CopyID:       "c-1",
		CheckedOutAt: now,
		DueAt:        now.Add(14 * 24 * time.Hour),
	}
	spec.Given().
		When("l-1", domain.CheckoutCopy{
			LoanID:       "l-1",
			PatronID:     "p-1",
			CopyID:       "c-1",
			CheckedOutAt: now,
		}, domain.DecideCheckoutCopy).
		Then(checkedOut)

	// Explicit due_at <= checked_out_at rejected
	spec.Given().
		When("l-2", domain.CheckoutCopy{
			LoanID:       "l-2",
			PatronID:     "p-1",
			CopyID:       "c-2",
			CheckedOutAt: now,
			DueAt:        now,
		}, domain.DecideCheckoutCopy).
		ThenErrorIs(domain.ErrInvalidLoanInput)

	// Rule 5 & 6: intact on-time return
	spec.Given(checkedOut).
		When("l-1", domain.ReturnCopy{
			LoanID:     "l-1",
			Condition:  "intact",
			ReturnedAt: now.Add(14 * 24 * time.Hour),
		}, domain.DecideReturnCopy).
		Then(events.LoanReturned{
			LoanID:      "l-1",
			PatronID:    "p-1",
			CopyID:      "c-1",
			ReturnedAt:  now.Add(14 * 24 * time.Hour),
			DueAt:       checkedOut.DueAt,
			Condition:   "intact",
			OverdueDays: 0,
		})

	// Rule 6: 1 minute past due_at -> overdue_days = 1; 25h past -> 2
	notes := "water stain"
	overdueRet := now.Add(14*24*time.Hour + 25*time.Hour)
	returned := events.LoanReturned{
		LoanID:      "l-1",
		PatronID:    "p-1",
		CopyID:      "c-1",
		ReturnedAt:  overdueRet,
		DueAt:       checkedOut.DueAt,
		Condition:   "damaged",
		OverdueDays: 2,
		Notes:       &notes,
	}
	spec.Given(checkedOut).
		When("l-1", domain.ReturnCopy{
			LoanID:     "l-1",
			Condition:  "damaged",
			Notes:      "water stain",
			ReturnedAt: overdueRet,
		}, domain.DecideReturnCopy).
		Then(returned)

	// Rule 7: double return and unknown loan rejected
	spec.Given(checkedOut, returned).
		When("l-1", domain.ReturnCopy{
			LoanID:     "l-1",
			Condition:  "intact",
			ReturnedAt: overdueRet.Add(time.Hour),
		}, domain.DecideReturnCopy).
		ThenErrorIs(domain.ErrLoanAlreadyReturned)

	spec.Given().
		When("missing", domain.ReturnCopy{
			LoanID:     "missing",
			Condition:  "intact",
			ReturnedAt: now,
		}, domain.DecideReturnCopy).
		ThenErrorIs(domain.ErrLoanNotFound)

	// Invalid condition rejected
	spec.Given(checkedOut).
		When("l-1", domain.ReturnCopy{
			LoanID:     "l-1",
			Condition:  "lost",
			ReturnedAt: now.Add(time.Hour),
		}, domain.DecideReturnCopy).
		ThenErrorIs(domain.ErrInvalidReturnCondition)

	if got := domain.ComputeOverdueDays(now, now.Add(time.Second)); got != 1 {
		t.Fatalf("expected 1 overdue day for 1s late, got %d", got)
	}
}

func TestStandingAndAvailabilityIdempotency(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	stSpec := spectest.For(t, domain.InitialPatronStanding, domain.EvolvePatronStanding)
	stSpec.Given(events.PatronStandingClosed{PatronID: "p-1", ClosedAt: now}).
		When("p-1", domain.ReinstatePatronStanding{PatronID: "p-1", ReinstatedAt: now.Add(time.Minute)}, domain.DecideReinstatePatronStanding).
		ThenNoEvents()

	// Stale out-of-order suspend does not override newer reinstate.
	stSpec.Given(events.PatronStandingReinstated{PatronID: "p-1", ReinstatedAt: now.Add(10 * time.Second)}).
		When("p-1", domain.SuspendPatronStanding{PatronID: "p-1", SuspendedAt: now}, domain.DecideSuspendPatronStanding).
		ThenNoEvents()

	// Reinstate arriving before delayed suspend advances UpdatedAt watermark.
	stSpec.Given(events.PatronStandingRegistered{PatronID: "p-1", RegisteredAt: now}).
		When("p-1", domain.ReinstatePatronStanding{PatronID: "p-1", ReinstatedAt: now.Add(10 * time.Second)}, domain.DecideReinstatePatronStanding).
		Then(events.PatronStandingReinstated{PatronID: "p-1", ReinstatedAt: now.Add(10 * time.Second)})

	// Source-version ordering overrides wall-clock timestamps (DEFECT-R3-1).
	future := now.Add(48 * time.Hour)
	stFuture := domain.PatronStanding{PatronID: "p-1", Status: domain.StandingSuspended, UpdatedAt: future, SourceVersion: 2, Exists: true}
	if evs, err := domain.DecideReinstatePatronStanding(stFuture, domain.ReinstatePatronStanding{PatronID: "p-1", ReinstatedAt: now, SourceVersion: 3}); err != nil || len(evs) != 1 {
		t.Fatalf("expected source_version 3 to supersede future-dated v2, got evs=%v err=%v", evs, err)
	}
	if evs, err := domain.DecideSuspendPatronStanding(stFuture, domain.SuspendPatronStanding{PatronID: "p-1", SuspendedAt: future.Add(time.Hour), SourceVersion: 1}); err != nil || len(evs) != 0 {
		t.Fatalf("expected stale source_version 1 to be ignored, got evs=%v err=%v", evs, err)
	}

	cpFuture := domain.CopyAvailability{CopyID: "c-1", Status: domain.AvailabilityUnavailable, Reason: "quarantined", UpdatedAt: future, SourceVersion: 3, Exists: true}
	if evs, err := domain.DecideMarkCopyAvailable(cpFuture, domain.MarkCopyAvailable{CopyID: "c-1", UpdatedAt: now, SourceVersion: 4}); err != nil || len(evs) != 1 {
		t.Fatalf("expected source_version 4 release to supersede future-dated quarantine v3, got evs=%v err=%v", evs, err)
	}
	if evs, err := domain.DecideMarkCopyUnavailable(cpFuture, domain.MarkCopyUnavailable{CopyID: "c-1", Reason: "quarantined", UpdatedAt: future.Add(time.Hour), SourceVersion: 2}); err != nil || len(evs) != 0 {
		t.Fatalf("expected stale source_version 2 to be ignored, got evs=%v err=%v", evs, err)
	}

	cpSpec := spectest.For(t, domain.InitialCopyAvailability, domain.EvolveCopyAvailability)
	cpSpec.Given(events.CopyMarkedUnavailable{CopyID: "c-1", Reason: "retired", UpdatedAt: now}).
		When("c-1", domain.MarkCopyAvailable{CopyID: "c-1", UpdatedAt: now.Add(time.Minute)}, domain.DecideMarkCopyAvailable).
		ThenNoEvents()
}
