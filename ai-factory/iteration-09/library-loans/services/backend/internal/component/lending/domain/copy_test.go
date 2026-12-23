package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

func TestCopyLifecycle(t *testing.T) {
	t0 := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t1.Add(time.Hour)
	t3 := t2.Add(time.Hour)
	isbn := "978-0-00-000000-0"
	added := eventsv1.CopyAdded{CopyID: "copy-1", Title: "The Book", ISBN: &isbn, AddedAt: t0}
	onLoan := eventsv1.CopyMarkedOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t1}
	restocked := eventsv1.CopyRestocked{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t2}
	quarantined := eventsv1.CopyQuarantined{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t3}
	spec := spectest.For(t, domain.InitialCopy, domain.EvolveCopy)

	spec.When("copy-1", domain.AddCopy{CopyID: "copy-1", Title: "The Book", ISBN: &isbn, AddedAt: t0}, domain.DecideAddCopy).
		Then(added).
		ThenState(func(s domain.CopyState) {
			if !s.Exists || s.Status != domain.CopyStatusAvailable || s.Title != "The Book" {
				t.Fatalf("unexpected copy state: %+v", s)
			}
		})

	dup := domain.AddCopy{CopyID: "copy-1", Title: "The Book", AddedAt: t0}
	spec.Given(added).When("copy-1", dup, domain.DecideAddCopy).ThenErrorIs(domain.ErrCopyAlreadyExists)
	emptyTitle := domain.AddCopy{CopyID: "copy-2", Title: "  ", AddedAt: t0}
	spec.When("copy-2", emptyTitle, domain.DecideAddCopy).ThenErrorIs(domain.ErrInvalidCopyTitle)

	spec.Given(added).When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t1}, domain.DecideMarkCopyOnLoan).
		Then(onLoan).
		ThenState(func(s domain.CopyState) {
			if s.Status != domain.CopyStatusOnLoan || s.ActiveLoanID != "loan-1" {
				t.Fatalf("unexpected on-loan state: %+v", s)
			}
		})
	spec.Given(added, onLoan).When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t2}, domain.DecideMarkCopyOnLoan).
		ThenNoEvents()
	spec.Given(added, onLoan).When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-2", MarkedAt: t2}, domain.DecideMarkCopyOnLoan).
		ThenNoEvents()
	spec.Given(added).When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t2, LoanReturned: true}, domain.DecideMarkCopyOnLoan).
		ThenNoEvents()
	spec.Given(added, quarantined).When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t2, LoanReturned: true}, domain.DecideMarkCopyOnLoan).
		ThenNoEvents()
	spec.Given(added, quarantined).When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t2}, domain.DecideMarkCopyOnLoan).
		ThenErrorIs(domain.ErrCopyQuarantined)
	spec.When("copy-1", domain.MarkCopyOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t1}, domain.DecideMarkCopyOnLoan).
		ThenErrorIs(domain.ErrCopyNotFound)

	spec.Given(added, onLoan).When("copy-1", domain.RestockCopy{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t2}, domain.DecideRestockCopy).
		Then(restocked).
		ThenState(func(s domain.CopyState) {
			if s.Status != domain.CopyStatusAvailable || s.ActiveLoanID != "" {
				t.Fatalf("unexpected restocked state: %+v", s)
			}
		})
	spec.Given(added, restocked).When("copy-1", domain.RestockCopy{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t2}, domain.DecideRestockCopy).
		ThenNoEvents()
	reLoaned := eventsv1.CopyMarkedOnLoan{CopyID: "copy-1", LoanID: "loan-2", MarkedAt: t3}
	spec.Given(added, onLoan, restocked, reLoaned).When("copy-1", domain.RestockCopy{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t3}, domain.DecideRestockCopy).
		ThenNoEvents()
	spec.Given(added, quarantined).When("copy-1", domain.RestockCopy{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t2}, domain.DecideRestockCopy).
		ThenErrorIs(domain.ErrCopyQuarantined)
	spec.When("copy-1", domain.RestockCopy{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t2}, domain.DecideRestockCopy).
		ThenErrorIs(domain.ErrCopyNotFound)

	spec.Given(added, onLoan).When("copy-1", domain.QuarantineCopy{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t3}, domain.DecideQuarantineCopy).
		Then(quarantined).
		ThenState(func(s domain.CopyState) {
			if s.Status != domain.CopyStatusQuarantined || s.ActiveLoanID != "" {
				t.Fatalf("unexpected quarantined state: %+v", s)
			}
		})
	spec.Given(added, quarantined).When("copy-1", domain.QuarantineCopy{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t3}, domain.DecideQuarantineCopy).
		ThenNoEvents()
	spec.Given(added, onLoan, restocked, reLoaned).When("copy-1", domain.QuarantineCopy{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t3}, domain.DecideQuarantineCopy).
		ThenNoEvents()
	spec.Given(added).When("copy-1", domain.QuarantineCopy{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t3}, domain.DecideQuarantineCopy).
		ThenErrorIs(domain.ErrCopyNotOnLoan)
	spec.When("copy-1", domain.QuarantineCopy{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t3}, domain.DecideQuarantineCopy).
		ThenErrorIs(domain.ErrCopyNotFound)
}
