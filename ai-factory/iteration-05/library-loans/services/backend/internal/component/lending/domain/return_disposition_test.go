package domain_test

import (
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

func returnedEvent(condition string) eventsv1.LoanReturned {
	return eventsv1.LoanReturned{
		CopyID:     copyID,
		LoanID:     loanID,
		ReturnedBy: patronID,
		Condition:  condition,
		ReturnedAt: "2026-01-10T10:00:00Z",
	}
}

func restockedEvent() eventsv1.CopyRestocked {
	return eventsv1.CopyRestocked{CopyID: copyID, LoanID: loanID, RestockedAt: "2026-01-10T10:01:00Z"}
}

func quarantinedEvent() eventsv1.CopyQuarantined {
	return eventsv1.CopyQuarantined{CopyID: copyID, LoanID: loanID, Reason: "damaged on return", QuarantinedAt: "2026-01-10T10:01:00Z"}
}

func validReturn() domain.ReturnCopy {
	return domain.ReturnCopy{CopyID: copyID, LoanID: loanID, ReturnedBy: patronID, Condition: "good", ReturnedAt: "2026-01-10T10:00:00Z"}
}

func validRestock() domain.RestockCopy {
	return domain.RestockCopy{CopyID: copyID, LoanID: loanID, RestockedAt: "2026-01-10T10:01:00Z"}
}

func validQuarantine() domain.QuarantineDamagedCopy {
	return domain.QuarantineDamagedCopy{CopyID: copyID, LoanID: loanID, Reason: "damaged on return", QuarantinedAt: "2026-01-10T10:01:00Z"}
}

func foldState(history ...domain.Event) domain.LoanCopy {
	state := domain.Initial(copyID)
	for _, event := range history {
		state = domain.Evolve(state, event)
	}
	return state
}

func TestRule06And07ReturnValidationAndMissingCopy(t *testing.T) {
	spec := newSpec(t)
	given := spec.Given(catalogedEvent(), checkedOutEvent())

	given.When(copyID, validReturn(), domain.DecideReturnCopy).Then(returnedEvent("good"))
	damagedReturn := validReturn()
	damagedReturn.Condition = "damaged"
	given.When(copyID, damagedReturn, domain.DecideReturnCopy).Then(returnedEvent("damaged"))

	invalidReturns := []domain.ReturnCopy{
		{CopyID: copyID, LoanID: loanID, ReturnedBy: patronID, Condition: "broken", ReturnedAt: "2026-01-10T10:00:00Z"},
		{CopyID: copyID, LoanID: loanID, ReturnedBy: patronID, Condition: "", ReturnedAt: "2026-01-10T10:00:00Z"},
		{CopyID: " ", LoanID: loanID, ReturnedBy: patronID, Condition: "good", ReturnedAt: "2026-01-10T10:00:00Z"},
		{CopyID: copyID, LoanID: " ", ReturnedBy: patronID, Condition: "good", ReturnedAt: "2026-01-10T10:00:00Z"},
		{CopyID: copyID, LoanID: loanID, ReturnedBy: " ", Condition: "good", ReturnedAt: "2026-01-10T10:00:00Z"},
		{CopyID: copyID, LoanID: loanID, ReturnedBy: patronID, Condition: "good", ReturnedAt: "nope"},
	}
	for _, cmd := range invalidReturns {
		given.When(copyID, cmd, domain.DecideReturnCopy).ThenErrorIs(domain.ErrInvalidReturnCondition)
		desk := domain.DeskReturnCopy{CopyID: cmd.CopyID, LoanID: cmd.LoanID, ReturnedBy: cmd.ReturnedBy, Condition: cmd.Condition, ReturnedAt: cmd.ReturnedAt}
		given.When(copyID, desk, domain.DecideDeskReturnCopy).ThenErrorIs(domain.ErrInvalidReturnCondition)
	}

	newSpec(t).When(copyID, validReturn(), domain.DecideReturnCopy).ThenErrorIs(domain.ErrCopyNotFound)
	desk := domain.DeskReturnCopy{CopyID: copyID, LoanID: loanID, ReturnedBy: librID, Condition: "good", ReturnedAt: "2026-01-10T10:00:00Z"}
	newSpec(t).When(copyID, desk, domain.DecideDeskReturnCopy).ThenErrorIs(domain.ErrCopyNotFound)
}

func TestRule08IdempotentRepeatReturn(t *testing.T) {
	spec := newSpec(t)
	histories := [][]domain.Event{
		{catalogedEvent(), checkedOutEvent(), returnedEvent("good")},
		{catalogedEvent(), checkedOutEvent(), returnedEvent("good"), restockedEvent()},
		{catalogedEvent(), checkedOutEvent(), returnedEvent("damaged"), quarantinedEvent()},
	}
	desk := domain.DeskReturnCopy{CopyID: copyID, LoanID: loanID, ReturnedBy: librID, Condition: "good", ReturnedAt: "2026-01-10T10:00:00Z"}
	for _, history := range histories {
		expected := foldState(history...)
		spec.Given(history...).When(copyID, validReturn(), domain.DecideReturnCopy).
			ThenNoEvents().
			ThenState(func(s domain.LoanCopy) {
				if s != expected {
					t.Fatalf("repeat return mutated state: got=%+v want=%+v", s, expected)
				}
			})
		spec.Given(history...).When(copyID, desk, domain.DecideDeskReturnCopy).
			ThenNoEvents().
			ThenState(func(s domain.LoanCopy) {
				if s != expected {
					t.Fatalf("desk repeat return mutated state: got=%+v want=%+v", s, expected)
				}
			})
	}
}

func TestRule09And10ReturnActiveLoanAndBorrower(t *testing.T) {
	spec := newSpec(t)
	active := spec.Given(catalogedEvent(), checkedOutEvent())

	active.When(copyID, validReturn(), domain.DecideReturnCopy).
		Then(returnedEvent("good")).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusPendingInspection || s.ActiveLoanID != "" || s.BorrowerID != "" ||
				s.LastReturnedLoanID != loanID || s.LastReturnCondition != "good" {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	wrongLoan := validReturn()
	wrongLoan.LoanID = "other-loan"
	active.When(copyID, wrongLoan, domain.DecideReturnCopy).ThenErrorIs(domain.ErrLoanNotActive)

	wrongBorrower := validReturn()
	wrongBorrower.ReturnedBy = patron2ID
	active.When(copyID, wrongBorrower, domain.DecideReturnCopy).ThenErrorIs(domain.ErrLoanNotActive)

	desk := domain.DeskReturnCopy{CopyID: copyID, LoanID: loanID, ReturnedBy: librID, Condition: "damaged", ReturnedAt: "2026-01-10T10:00:00Z"}
	active.When(copyID, desk, domain.DecideDeskReturnCopy).
		Then(eventsv1.LoanReturned{CopyID: copyID, LoanID: loanID, ReturnedBy: librID, Condition: "damaged", ReturnedAt: "2026-01-10T10:00:00Z"})

	notCheckedOut := spec.Given(catalogedEvent())
	notCheckedOut.When(copyID, validReturn(), domain.DecideReturnCopy).ThenErrorIs(domain.ErrLoanNotActive)

	pendingOther := spec.Given(catalogedEvent(), checkedOutEvent())
	repeatDifferent := validReturn()
	repeatDifferent.LoanID = "different"
	pendingOther.When(copyID, repeatDifferent, domain.DecideReturnCopy).ThenErrorIs(domain.ErrLoanNotActive)
}

func TestRule12RestockCopy(t *testing.T) {
	spec := newSpec(t)
	pending := []domain.Event{catalogedEvent(), checkedOutEvent(), returnedEvent("good")}
	spec.Given(pending...).When(copyID, validRestock(), domain.DecideRestockCopy).
		Then(restockedEvent()).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusAvailable {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	newSpec(t).When(copyID, validRestock(), domain.DecideRestockCopy).ThenErrorIs(domain.ErrCopyNotFound)

	restockedHistory := append(append([]domain.Event{}, pending...), restockedEvent())
	expectedRestocked := foldState(restockedHistory...)
	spec.Given(restockedHistory...).When(copyID, validRestock(), domain.DecideRestockCopy).
		ThenNoEvents().
		ThenState(func(s domain.LoanCopy) {
			if s != expectedRestocked {
				t.Fatalf("restock noop mutated state: got=%+v want=%+v", s, expectedRestocked)
			}
		})

	invalidCommands := []domain.RestockCopy{
		{CopyID: " ", LoanID: loanID, RestockedAt: "2026-01-10T10:01:00Z"},
		{CopyID: copyID, LoanID: " ", RestockedAt: "2026-01-10T10:01:00Z"},
		{CopyID: copyID, LoanID: loanID, RestockedAt: ""},
		{CopyID: copyID, LoanID: loanID, RestockedAt: "not-a-time"},
	}
	for _, cmd := range invalidCommands {
		newSpec(t).When(copyID, cmd, domain.DecideRestockCopy).ThenErrorIs(domain.ErrInvalidReturnCondition)
		spec.Given(restockedHistory...).When(copyID, cmd, domain.DecideRestockCopy).ThenErrorIs(domain.ErrInvalidReturnCondition)
	}

	wrongLoan := validRestock()
	wrongLoan.LoanID = "other-loan"
	spec.Given(pending...).When(copyID, wrongLoan, domain.DecideRestockCopy).
		ThenErrorIs(domain.ErrCopyNotPendingDisposition)
	spec.Given(restockedHistory...).When(copyID, wrongLoan, domain.DecideRestockCopy).
		ThenErrorIs(domain.ErrCopyNotPendingDisposition)
	spec.Given(catalogedEvent(), checkedOutEvent(), returnedEvent("damaged"), quarantinedEvent()).
		When(copyID, validRestock(), domain.DecideRestockCopy).
		ThenErrorIs(domain.ErrCopyNotPendingDisposition)
}

func TestRule13QuarantineDamagedCopy(t *testing.T) {
	spec := newSpec(t)
	cmd := validQuarantine()
	pending := []domain.Event{catalogedEvent(), checkedOutEvent(), returnedEvent("damaged")}
	spec.Given(pending...).When(copyID, cmd, domain.DecideQuarantineDamagedCopy).
		Then(quarantinedEvent()).
		ThenState(func(s domain.LoanCopy) {
			if s.Status != domain.StatusQuarantined || s.QuarantineReason != "damaged on return" {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	newSpec(t).When(copyID, cmd, domain.DecideQuarantineDamagedCopy).ThenErrorIs(domain.ErrCopyNotFound)

	quarantinedHistory := append(append([]domain.Event{}, pending...), quarantinedEvent())
	expectedQuarantined := foldState(quarantinedHistory...)
	spec.Given(quarantinedHistory...).When(copyID, cmd, domain.DecideQuarantineDamagedCopy).
		ThenNoEvents().
		ThenState(func(s domain.LoanCopy) {
			if s != expectedQuarantined {
				t.Fatalf("quarantine noop mutated state: got=%+v want=%+v", s, expectedQuarantined)
			}
		})

	emptyReason := cmd
	emptyReason.Reason = "  "
	spec.Given(pending...).When(copyID, emptyReason, domain.DecideQuarantineDamagedCopy).
		ThenErrorIs(domain.ErrInvalidReturnCondition)
	spec.Given(quarantinedHistory...).When(copyID, emptyReason, domain.DecideQuarantineDamagedCopy).
		ThenErrorIs(domain.ErrInvalidReturnCondition)

	invalidTimestamp := cmd
	invalidTimestamp.QuarantinedAt = "not-a-time"
	spec.Given(quarantinedHistory...).When(copyID, invalidTimestamp, domain.DecideQuarantineDamagedCopy).
		ThenErrorIs(domain.ErrInvalidReturnCondition)

	wrongLoan := cmd
	wrongLoan.LoanID = "other-loan"
	spec.Given(pending...).When(copyID, wrongLoan, domain.DecideQuarantineDamagedCopy).
		ThenErrorIs(domain.ErrCopyNotPendingDisposition)

	availableHistory := []domain.Event{catalogedEvent(), checkedOutEvent(), returnedEvent("good"), restockedEvent()}
	spec.Given(availableHistory...).When(copyID, cmd, domain.DecideQuarantineDamagedCopy).
		ThenErrorIs(domain.ErrCopyNotPendingDisposition)
}
