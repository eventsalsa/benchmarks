package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

func TestCopyDecider(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialCopy, domain.EvolveCopy)

	registered := eventsv1.CopyRegistered{
		CopyID:       "c-1",
		ISBN:         "978-0134190440",
		Title:        "The Go Programming Language",
		Author:       "Donovan & Kernighan",
		Branch:       "central",
		RegisteredAt: now,
	}

	t.Run("register sets available and rejects blank fields", func(t *testing.T) {
		spec.Given().
			When("c-1", domain.RegisterCopy{
				CopyID: "c-1", ISBN: " 978-0134190440 ", Title: " The Go Programming Language ",
				Author: " Donovan & Kernighan ", Branch: " central ", RegisteredAt: now,
			}, domain.DecideRegisterCopy).
			Then(registered).
			ThenState(func(s domain.Copy) {
				if s.Status != domain.StatusAvailable {
					t.Fatalf("expected available, got %s", s.Status)
				}
			})

		spec.Given().
			When("c-1", domain.RegisterCopy{
				CopyID: "c-1", ISBN: "", Title: "T", Author: "A", Branch: "B", RegisteredAt: now,
			}, domain.DecideRegisterCopy).
			ThenErrorIs(domain.ErrInvalidCopyDetails)

		spec.Given(registered).
			When("c-1", domain.RegisterCopy{
				CopyID: "c-1", ISBN: "978-0134190440", Title: "T", Author: "A", Branch: "B", RegisteredAt: now,
			}, domain.DecideRegisterCopy).
			ThenErrorIs(domain.ErrCopyAlreadyExists)
	})

	t.Run("checkout restock quarantine and release transitions", func(t *testing.T) {
		checkedOut := eventsv1.CopyCheckedOut{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(time.Minute)}
		spec.Given(registered).
			When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(time.Minute)}, domain.DecideMarkCopyCheckedOut).
			Then(checkedOut)

		// Idempotent redelivery
		spec.Given(registered, checkedOut).
			When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(time.Minute)}, domain.DecideMarkCopyCheckedOut).
			ThenNoEvents()

		// Different loan rejected while checked out
		spec.Given(registered, checkedOut).
			When("c-1", domain.MarkCopyCheckedOut{CopyID: "c-1", LoanID: "l-2", OccurredAt: now.Add(time.Minute)}, domain.DecideMarkCopyCheckedOut).
			ThenErrorIs(domain.ErrCopyNotAvailable)

		// Intact return -> restock
		spec.Given(registered, checkedOut).
			When("c-1", domain.RestockCopy{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(time.Hour)}, domain.DecideRestockCopy).
			Then(eventsv1.CopyRestocked{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(time.Hour)})

		// Damaged return -> quarantine
		loanID := "l-1"
		quarantined := eventsv1.CopyQuarantined{CopyID: "c-1", LoanID: &loanID, Reason: "returned damaged", OccurredAt: now.Add(time.Hour)}
		spec.Given(registered, checkedOut).
			When("c-1", domain.QuarantineCopy{CopyID: "c-1", LoanID: &loanID, Reason: "returned damaged", OccurredAt: now.Add(time.Hour)}, domain.DecideQuarantineCopy).
			Then(quarantined)

		// Release quarantined -> available; release available -> rejected
		spec.Given(registered, quarantined).
			When("c-1", domain.ReleaseCopyFromQuarantine{CopyID: "c-1", OccurredAt: now.Add(2 * time.Hour)}, domain.DecideReleaseCopyFromQuarantine).
			Then(eventsv1.CopyReleasedFromQuarantine{CopyID: "c-1", OccurredAt: now.Add(2 * time.Hour)})

		spec.Given(registered).
			When("c-1", domain.ReleaseCopyFromQuarantine{CopyID: "c-1", OccurredAt: now.Add(2 * time.Hour)}, domain.DecideReleaseCopyFromQuarantine).
			ThenErrorIs(domain.ErrCopyNotQuarantined)
	})

	t.Run("retire rules", func(t *testing.T) {
		checkedOut := eventsv1.CopyCheckedOut{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(time.Minute)}
		retired := eventsv1.CopyRetired{CopyID: "c-1", Reason: "worn out", OccurredAt: now.Add(time.Hour)}

		spec.Given(registered, checkedOut).
			When("c-1", domain.RetireCopy{CopyID: "c-1", Reason: "worn out", OccurredAt: now.Add(time.Hour)}, domain.DecideRetireCopy).
			ThenErrorIs(domain.ErrCopyCheckedOut)

		spec.Given(registered).
			When("c-1", domain.RetireCopy{CopyID: "c-1", Reason: "worn out", OccurredAt: now.Add(time.Hour)}, domain.DecideRetireCopy).
			Then(retired)

		spec.Given(registered, retired).
			When("c-1", domain.RetireCopy{CopyID: "c-1", Reason: "again", OccurredAt: now.Add(2 * time.Hour)}, domain.DecideRetireCopy).
			ThenErrorIs(domain.ErrCopyAlreadyRetired)

		spec.Given(registered, retired).
			When("c-1", domain.RestockCopy{CopyID: "c-1", LoanID: "l-1", OccurredAt: now.Add(2 * time.Hour)}, domain.DecideRestockCopy).
			ThenErrorIs(domain.ErrCopyRetired)
	})

	t.Run("checkout status policy maps checkout notice to MarkCopyCheckedOut", func(t *testing.T) {
		cmd := domain.CheckoutStatusPolicy(domain.CopyCheckedOutNotice{CopyID: "c-1", LoanID: "l-1", OccurredAt: now})
		if cmd.CopyID != "c-1" || cmd.LoanID != "l-1" || !cmd.OccurredAt.Equal(now) {
			t.Fatalf("unexpected CheckoutStatusPolicy output: %+v", cmd)
		}
	})

	t.Run("return disposition policy branches intact vs damaged", func(t *testing.T) {
		intact := domain.ReturnDispositionPolicy(domain.CopyReturnedNotice{CopyID: "c-1", LoanID: "l-1", Damaged: false, OccurredAt: now})
		if _, ok := intact.(domain.RestockCopy); !ok {
			t.Fatalf("expected RestockCopy for intact return, got %T", intact)
		}
		damaged := domain.ReturnDispositionPolicy(domain.CopyReturnedNotice{CopyID: "c-1", LoanID: "l-1", Damaged: true, OccurredAt: now})
		if _, ok := damaged.(domain.QuarantineCopy); !ok {
			t.Fatalf("expected QuarantineCopy for damaged return, got %T", damaged)
		}
	})
}
