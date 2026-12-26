package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

func TestCopySpec(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialCopy, domain.EvolveCopy)

	registered := eventsv1.CopyRegistered{
		CopyID:       "copy-1",
		ISBN:         "978-0134190440",
		Title:        "The Go Programming Language",
		Author:       "Alan Donovan",
		RegisteredAt: now,
	}

	// Rule 7: Register copy and duplicate rejection.
	spec.When("copy-1", domain.RegisterCopy{
		CopyID:       "copy-1",
		ISBN:         "978-0134190440",
		Title:        "The Go Programming Language",
		Author:       "Alan Donovan",
		RegisteredAt: now,
	}, domain.DecideRegisterCopy).Then(registered)

	spec.When("copy-1", domain.RegisterCopy{
		CopyID: "copy-1",
		ISBN:   "",
		Title:  "Bad",
		Author: "Author",
	}, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrInvalidCopyInput)

	spec.Given(registered).When("copy-1", domain.RegisterCopy{
		CopyID:       "copy-1",
		ISBN:         "978-0134190440",
		Title:        "Duplicate",
		Author:       "Author",
		RegisteredAt: now,
	}, domain.DecideRegisterCopy).ThenErrorIs(domain.ErrCopyAlreadyExists)

	// Rule 8: Not found and blank loan_id rejections.
	spec.When("copy-missing", domain.MarkCopyBorrowed{
		CopyID:     "copy-missing",
		LoanID:     "loan-1",
		BorrowedAt: now,
	}, domain.DecideMarkCopyBorrowed).ThenErrorIs(domain.ErrCopyNotFound)

	spec.Given(registered).When("copy-1", domain.MarkCopyBorrowed{
		CopyID:     "copy-1",
		LoanID:     "   ",
		BorrowedAt: now,
	}, domain.DecideMarkCopyBorrowed).ThenErrorIs(domain.ErrInvalidLoanInput)

	// Rule 8: Mark borrowed, idempotent same loan, conflict different loan.
	spec.Given(registered).When("copy-1", domain.MarkCopyBorrowed{
		CopyID:     "copy-1",
		LoanID:     "loan-1",
		BorrowedAt: now,
	}, domain.DecideMarkCopyBorrowed).Then(eventsv1.CopyBorrowed{
		CopyID:     "copy-1",
		LoanID:     "loan-1",
		BorrowedAt: now,
	})

	borrowed := eventsv1.CopyBorrowed{CopyID: "copy-1", LoanID: "loan-1", BorrowedAt: now}
	spec.Given(registered, borrowed).When("copy-1", domain.MarkCopyBorrowed{
		CopyID:     "copy-1",
		LoanID:     "loan-1",
		BorrowedAt: now,
	}, domain.DecideMarkCopyBorrowed).ThenNoEvents()

	spec.Given(registered, borrowed).When("copy-1", domain.MarkCopyBorrowed{
		CopyID:     "copy-1",
		LoanID:     "loan-2",
		BorrowedAt: now,
	}, domain.DecideMarkCopyBorrowed).ThenErrorIs(domain.ErrCopyNotAvailable)

	// Rule 9: Restock borrowed copy, idempotent when already available.
	spec.Given(registered, borrowed).When("copy-1", domain.RestockCopy{
		CopyID:      "copy-1",
		LoanID:      "loan-1",
		RestockedAt: now.Add(time.Hour),
	}, domain.DecideRestockCopy).Then(eventsv1.CopyRestocked{
		CopyID:      "copy-1",
		LoanID:      "loan-1",
		RestockedAt: now.Add(time.Hour),
	})

	spec.Given(registered).When("copy-1", domain.RestockCopy{
		CopyID:      "copy-1",
		LoanID:      "loan-1",
		RestockedAt: now.Add(time.Hour),
	}, domain.DecideRestockCopy).ThenNoEvents()

	// Rule 9: Not found, blank loan_id, mismatched loan_id rejections.
	spec.When("copy-missing", domain.RestockCopy{
		CopyID:      "copy-missing",
		LoanID:      "loan-1",
		RestockedAt: now.Add(time.Hour),
	}, domain.DecideRestockCopy).ThenErrorIs(domain.ErrCopyNotFound)

	spec.Given(registered, borrowed).When("copy-1", domain.RestockCopy{
		CopyID:      "copy-1",
		LoanID:      "",
		RestockedAt: now.Add(time.Hour),
	}, domain.DecideRestockCopy).ThenErrorIs(domain.ErrInvalidLoanInput)

	spec.Given(registered, borrowed).When("copy-1", domain.RestockCopy{
		CopyID:      "copy-1",
		LoanID:      "loan-other",
		RestockedAt: now.Add(time.Hour),
	}, domain.DecideRestockCopy).ThenErrorIs(domain.ErrCopyNotBorrowed)

	// Rule 10: Quarantine borrowed copy, idempotent, blocks checkout.
	spec.When("copy-missing", domain.QuarantineCopy{
		CopyID:        "copy-missing",
		LoanID:        "loan-1",
		QuarantinedAt: now.Add(time.Hour),
	}, domain.DecideQuarantineCopy).ThenErrorIs(domain.ErrCopyNotFound)

	spec.Given(registered).When("copy-1", domain.QuarantineCopy{
		CopyID:        "copy-1",
		LoanID:        "loan-1",
		QuarantinedAt: now.Add(time.Hour),
	}, domain.DecideQuarantineCopy).ThenErrorIs(domain.ErrCopyNotBorrowed)

	spec.Given(registered, borrowed).When("copy-1", domain.QuarantineCopy{
		CopyID:        "copy-1",
		LoanID:        "",
		QuarantinedAt: now.Add(time.Hour),
	}, domain.DecideQuarantineCopy).ThenErrorIs(domain.ErrInvalidLoanInput)
	quarantined := eventsv1.CopyQuarantined{
		CopyID:        "copy-1",
		LoanID:        "loan-1",
		Reason:        domain.DefaultDamageReason,
		QuarantinedAt: now.Add(time.Hour),
	}
	spec.Given(registered, borrowed).When("copy-1", domain.QuarantineCopy{
		CopyID:        "copy-1",
		LoanID:        "loan-1",
		Reason:        "",
		QuarantinedAt: now.Add(time.Hour),
	}, domain.DecideQuarantineCopy).Then(quarantined)

	spec.Given(registered, borrowed, quarantined).When("copy-1", domain.QuarantineCopy{
		CopyID:        "copy-1",
		LoanID:        "loan-1",
		QuarantinedAt: now.Add(2 * time.Hour),
	}, domain.DecideQuarantineCopy).ThenNoEvents()

	spec.Given(registered, borrowed, quarantined).When("copy-1", domain.MarkCopyBorrowed{
		CopyID:     "copy-1",
		LoanID:     "loan-2",
		BorrowedAt: now.Add(2 * time.Hour),
	}, domain.DecideMarkCopyBorrowed).ThenErrorIs(domain.ErrCopyNotAvailable)

	spec.Given(registered, borrowed, quarantined).When("copy-1", domain.RestockCopy{
		CopyID:      "copy-1",
		LoanID:      "loan-1",
		RestockedAt: now.Add(2 * time.Hour),
	}, domain.DecideRestockCopy).ThenErrorIs(domain.ErrCopyNotBorrowed)
}
