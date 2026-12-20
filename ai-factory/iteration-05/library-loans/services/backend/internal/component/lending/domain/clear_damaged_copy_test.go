package domain_test

import (
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func clearedEvent(notes string) eventsv1.DamagedCopyCleared {
	return eventsv1.DamagedCopyCleared{
		CopyID:    copyID,
		ClearedBy: librID,
		Notes:     notes,
		ClearedAt: "2026-01-10T10:02:00Z",
	}
}

func validClearance() domain.ClearDamagedCopy {
	return domain.ClearDamagedCopy{
		CopyID:    copyID,
		ClearedBy: librID,
		Notes:     "repaired spine",
		ClearedAt: "2026-01-10T10:02:00Z",
	}
}

func quarantinedHistory() []domain.Event {
	return []domain.Event{catalogedEvent(), checkedOutEvent(), returnedEvent("damaged"), quarantinedEvent()}
}

func TestClearDamagedCopyRule14(t *testing.T) {
	spec := newSpec(t)
	history := quarantinedHistory()

	spec.Given(history...).When(copyID, validClearance(), domain.DecideClearDamagedCopy).
		Then(clearedEvent("repaired spine")).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusAvailable || s.QuarantineReason != "" ||
				s.UpdatedAt != "2026-01-10T10:02:00Z" {
				t.Fatalf("unexpected cleared state: %+v", s)
			}
		})

	afterClear := append(append([]domain.Event{}, history...), clearedEvent("repaired spine"))
	recheckout := validCheckout()
	recheckout.LoanID = "loan-2"
	expectedCheckout := checkedOutEvent()
	expectedCheckout.LoanID = "loan-2"
	newSpec(t).Given(afterClear...).When(copyID, recheckout, domain.DecideCheckoutCopy).
		Then(expectedCheckout).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusCheckedOut || s.ActiveLoanID != "loan-2" || s.BorrowerID != patronID {
				t.Fatalf("unexpected recheckout state: %+v", s)
			}
		})
}

func TestClearDamagedCopyRule14TrimmingAndOptionalNotes(t *testing.T) {
	spec := newSpec(t)
	history := quarantinedHistory()

	trimmed := domain.ClearDamagedCopy{
		CopyID:    "  " + copyID + "  ",
		ClearedBy: "  " + librID + "  ",
		Notes:     "  repaired spine  ",
		ClearedAt: "  2026-01-10T10:02:00Z  ",
	}
	spec.Given(history...).When(copyID, trimmed, domain.DecideClearDamagedCopy).
		Then(clearedEvent("repaired spine")).
		ThenState(func(s domain.LoanCopy) {
			if s.UpdatedAt != "2026-01-10T10:02:00Z" {
				t.Fatalf("unexpected updated_at: %+v", s)
			}
		})

	for _, notes := range []string{"", "   ", "\t"} {
		cmd := validClearance()
		cmd.Notes = notes
		spec.Given(history...).When(copyID, cmd, domain.DecideClearDamagedCopy).
			Then(clearedEvent(""))
	}
}

func TestClearDamagedCopyRule14Validation(t *testing.T) {
	spec := newSpec(t)
	history := quarantinedHistory()

	mutations := []func(*domain.ClearDamagedCopy){
		func(c *domain.ClearDamagedCopy) { c.CopyID = "   " },
		func(c *domain.ClearDamagedCopy) { c.ClearedBy = "" },
		func(c *domain.ClearDamagedCopy) { c.ClearedBy = "\t" },
		func(c *domain.ClearDamagedCopy) { c.ClearedAt = "" },
		func(c *domain.ClearDamagedCopy) { c.ClearedAt = "not-a-timestamp" },
		func(c *domain.ClearDamagedCopy) { c.ClearedAt = "2026-01-10" },
	}
	for _, mutate := range mutations {
		cmd := validClearance()
		mutate(&cmd)
		spec.Given(history...).When(copyID, cmd, domain.DecideClearDamagedCopy).
			ThenErrorIs(domain.ErrInvalidClearance)
		newSpec(t).When(copyID, cmd, domain.DecideClearDamagedCopy).
			ThenErrorIs(domain.ErrInvalidClearance)
	}
}

func TestClearDamagedCopyRule14StateErrors(t *testing.T) {
	spec := newSpec(t)

	newSpec(t).When(copyID, validClearance(), domain.DecideClearDamagedCopy).
		ThenErrorIs(domain.ErrCopyNotFound)

	nonQuarantined := [][]domain.Event{
		{catalogedEvent()},
		{catalogedEvent(), checkedOutEvent()},
		{catalogedEvent(), checkedOutEvent(), returnedEvent("good")},
		{catalogedEvent(), checkedOutEvent(), returnedEvent("damaged")},
	}
	for _, history := range nonQuarantined {
		spec.Given(history...).When(copyID, validClearance(), domain.DecideClearDamagedCopy).
			ThenErrorIs(domain.ErrCopyNotQuarantined)
	}
}
