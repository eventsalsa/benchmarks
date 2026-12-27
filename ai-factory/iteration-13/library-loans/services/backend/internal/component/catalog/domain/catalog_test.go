package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

func TestBookLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialBook, domain.EvolveBook)

	added := events.BookAdded{
		BookID:        "b-1",
		ISBN:          "978-0134190440",
		Title:         "The Go Programming Language",
		Author:        "Alan Donovan",
		PublishedYear: 2015,
		AddedAt:       now,
	}

	spec.Given().
		When("b-1", domain.AddBook{
			BookID:        "b-1",
			ISBN:          "978-0134190440",
			Title:         "The Go Programming Language",
			Author:        "Alan Donovan",
			PublishedYear: 2015,
			AddedAt:       now,
		}, domain.DecideAddBook).
		Then(added)

	spec.Given().
		When("b-2", domain.AddBook{
			BookID:        "b-2",
			ISBN:          "978-0",
			Title:         "Too Old",
			Author:        "Anon",
			PublishedYear: 1400,
			AddedAt:       now,
		}, domain.DecideAddBook).
		ThenErrorIs(domain.ErrInvalidBookInput)

	spec.Given(added).
		When("b-1", domain.UpdateBook{
			BookID:        "b-1",
			Title:         "Go Programming Language 2e",
			Author:        "Donovan & Kernighan",
			PublishedYear: 2026,
			UpdatedAt:     now.Add(time.Minute),
		}, domain.DecideUpdateBook).
		Then(events.BookUpdated{
			BookID:        "b-1",
			Title:         "Go Programming Language 2e",
			Author:        "Donovan & Kernighan",
			PublishedYear: 2026,
			UpdatedAt:     now.Add(time.Minute),
		})
}

func TestCopyLifecycleAndOutOfOrderFencing(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialCopy, domain.EvolveCopy)

	added := events.CopyAdded{CopyID: "c-1", BookID: "b-1", Barcode: "BC-001", AddedAt: now}
	checkedOut := events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-1", CheckedAt: now.Add(time.Minute)}
	loanID := "l-1"
	quarantined := events.CopyQuarantined{
		CopyID:        "c-1",
		LoanID:        &loanID,
		Reason:        "torn cover",
		QuarantinedAt: now.Add(2 * time.Minute),
	}
	retired := events.CopyRetired{CopyID: "c-1", Reason: "lost", RetiredAt: now.Add(3 * time.Minute)}

	spec.Given().
		When("c-1", domain.AddCopy{CopyID: "c-1", BookID: "b-1", Barcode: "BC-001", AddedAt: now}, domain.DecideAddCopy).
		Then(added)

	// Idempotent duplicate checkout for same loan
	spec.Given(added, checkedOut).
		When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-1", CheckedAt: now.Add(2 * time.Minute)}, domain.DecideMarkCopyCheckedOut).
		ThenNoEvents()

	// Out-of-order: delayed checkout arrives after loan already recorded as returned -> no-op
	spec.Given(added).
		When("c-1", domain.MarkCopyCheckedOut{
			CopyID: "c-1", LoanID: "l-1", CheckedAt: now.Add(time.Minute), PriorLoanState: domain.LoanFenceReturned,
		}, domain.DecideMarkCopyCheckedOut).
		ThenNoEvents()

	// Out-of-order: stale checkout (earlier timestamp than active loan) -> no-op
	spec.Given(added, checkedOut).
		When("c-1", domain.MarkCopyCheckedOut{
			CopyID: "c-1", LoanID: "l-0", CheckedAt: now.Add(30 * time.Second),
		}, domain.DecideMarkCopyCheckedOut).
		ThenNoEvents()

	// Same-timestamp AddCopy(now) -> MarkCopyCheckedOut(now) still succeeds.
	spec.Given(added).
		When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-same", CheckedAt: now}, domain.DecideMarkCopyCheckedOut).
		Then(events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-same", CheckedAt: now})

	// DEFECT-R2-1: delayed checkout(l-1, t=1) arriving after l-2(t=3) returned(t=4) must NOT resurrect l-1.
	l2ID := "l-2"
	spec.Given(
		added,
		events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-2", CheckedAt: now.Add(3 * time.Minute)},
		events.CopyRestocked{CopyID: "c-1", LoanID: &l2ID, RestockedAt: now.Add(4 * time.Minute)},
	).
		When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-1", CheckedAt: now.Add(1 * time.Minute)}, domain.DecideMarkCopyCheckedOut).
		ThenNoEvents()

	// DEFECT-R4-1: immediate re-checkout L2(t=110ms) after L1(t=100ms) returned with consumer time t=150ms MUST be accepted.
	l1ID := "l-1"
	spec.Given(
		added,
		events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-1", CheckedAt: now.Add(100 * time.Millisecond)},
		events.CopyRestocked{CopyID: "c-1", LoanID: &l1ID, RestockedAt: now.Add(150 * time.Millisecond)},
	).
		When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-2", CheckedAt: now.Add(110 * time.Millisecond)}, domain.DecideMarkCopyCheckedOut).
		Then(events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-2", CheckedAt: now.Add(110 * time.Millisecond)})

	// Equal-timestamp tie-breaking between different loans is deterministic.
	spec.Given(added, events.CopyCheckedOut{CopyID: "c-1", LoanID: "loan-b", CheckedAt: now.Add(time.Minute)}).
		When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "loan-a", CheckedAt: now.Add(time.Minute)}, domain.DecideMarkCopyCheckedOut).
		ThenNoEvents()

	// Consecutive loan checkout(l-2) arriving before return(l-1) supersedes stale l-1 cleanly
	spec.Given(added, checkedOut).
		When("c-1", domain.MarkCopyCheckedOut{
			CopyID: "c-1", LoanID: "l-2", CheckedAt: now.Add(2 * time.Minute),
		}, domain.DecideMarkCopyCheckedOut).
		Then(events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-2", CheckedAt: now.Add(2 * time.Minute)})

	// Stale intact return(l-1) arriving while l-2 is active must NOT release l-2
	spec.Given(added, events.CopyCheckedOut{CopyID: "c-1", LoanID: "l-2", CheckedAt: now.Add(2 * time.Minute)}).
		When("c-1", domain.RestockCopy{CopyID: "c-1", LoanID: "l-1", RestockedAt: now.Add(90 * time.Second)}, domain.DecideRestockCopy).
		ThenNoEvents()

	// Stale intact return(l-1) arriving after copy was quarantined must NOT un-quarantine
	spec.Given(added, quarantined).
		When("c-1", domain.RestockCopy{CopyID: "c-1", LoanID: "l-1", RestockedAt: now.Add(90 * time.Second)}, domain.DecideRestockCopy).
		ThenNoEvents()

	// Duplicate return for already-returned loan -> no-op
	spec.Given(added, checkedOut).
		When("c-1", domain.RestockCopy{
			CopyID: "c-1", LoanID: "l-1", RestockedAt: now.Add(2 * time.Minute), PriorLoanState: domain.LoanFenceReturned,
		}, domain.DecideRestockCopy).
		ThenNoEvents()

	// Checkout racing with retirement stays retired (no DLQ storm)
	spec.Given(added, retired).
		When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-9", CheckedAt: now.Add(4 * time.Minute)}, domain.DecideMarkCopyCheckedOut).
		ThenNoEvents()

	// Restock intact copy
	spec.Given(added, checkedOut).
		When("c-1", domain.RestockCopy{CopyID: "c-1", LoanID: "l-1", RestockedAt: now.Add(2 * time.Minute)}, domain.DecideRestockCopy).
		Then(events.CopyRestocked{CopyID: "c-1", LoanID: &loanID, RestockedAt: now.Add(2 * time.Minute)})

	// Quarantine damaged copy & release
	spec.Given(added, checkedOut).
		When("c-1", domain.QuarantineCopy{CopyID: "c-1", LoanID: "l-1", Reason: "torn cover", QuarantinedAt: now.Add(2 * time.Minute)}, domain.DecideQuarantineCopy).
		Then(quarantined)

	spec.Given(added, quarantined).
		When("c-1", domain.ReleaseQuarantine{CopyID: "c-1", ReleasedAt: now.Add(3 * time.Minute)}, domain.DecideReleaseQuarantine).
		Then(events.CopyQuarantineReleased{CopyID: "c-1", ReleasedAt: now.Add(3 * time.Minute)})

	spec.Given(added).
		When("c-1", domain.ReleaseQuarantine{CopyID: "c-1", ReleasedAt: now.Add(3 * time.Minute)}, domain.DecideReleaseQuarantine).
		ThenErrorIs(domain.ErrCopyNotQuarantined)

	// Retire blocks restock, quarantine, release, and double retire
	spec.Given(added, retired).
		When("c-1", domain.RestockCopy{CopyID: "c-1", LoanID: "l-1", RestockedAt: now.Add(4 * time.Minute)}, domain.DecideRestockCopy).
		ThenErrorIs(domain.ErrCopyRetired)

	spec.Given(added, retired).
		When("c-1", domain.QuarantineCopy{CopyID: "c-1", LoanID: "l-1", Reason: "dmg", QuarantinedAt: now.Add(4 * time.Minute)}, domain.DecideQuarantineCopy).
		ThenErrorIs(domain.ErrCopyRetired)

	spec.Given(added, retired).
		When("c-1", domain.RetireCopy{CopyID: "c-1", Reason: "again", RetiredAt: now.Add(4 * time.Minute)}, domain.DecideRetireCopy).
		ThenErrorIs(domain.ErrCopyAlreadyRetired)
}

func TestCopyReturnPolicy(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	cmd, err := domain.DecideCopyReturnPolicy(domain.LoanReturnedNotice{
		LoanID: "l-1", CopyID: "c-1", Condition: "intact", ReturnedAt: now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := cmd.(domain.RestockCopy); !ok {
		t.Fatalf("expected RestockCopy, got %T", cmd)
	}

	cmd, err = domain.DecideCopyReturnPolicy(domain.LoanReturnedNotice{
		LoanID: "l-2", CopyID: "c-2", Condition: "damaged", Notes: "water damage", ReturnedAt: now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	q, ok := cmd.(domain.QuarantineCopy)
	if !ok || q.Reason != "water damage" {
		t.Fatalf("expected QuarantineCopy(water damage), got %#v", cmd)
	}
}
