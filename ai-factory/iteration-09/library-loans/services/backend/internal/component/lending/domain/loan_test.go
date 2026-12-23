package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

func TestCheckOutLoan(t *testing.T) {
	t0 := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	due := t0.Add(14 * 24 * time.Hour)
	cmd := domain.CheckOutLoan{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", CheckedOutAt: t0, DueAt: due,
		PatronExists: true, PatronSuspended: false, CopyAvailable: true, CopyReserved: false,
	}
	checkedOut := eventsv1.LoanCheckedOut{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", CheckedOutAt: t0, DueAt: due,
	}
	spec := spectest.For(t, domain.InitialLoan, domain.EvolveLoan)

	spec.When("loan-1", cmd, domain.DecideCheckOutLoan).Then(checkedOut).ThenState(func(s domain.LoanState) {
		if !s.Exists || s.Status != domain.LoanStatusActive || s.CopyID != "copy-1" || s.PatronID != "patron-1" || !s.DueAt.Equal(due) {
			t.Fatalf("unexpected loan state: %+v", s)
		}
	})
	spec.Given(checkedOut).When("loan-1", cmd, domain.DecideCheckOutLoan).ThenErrorIs(domain.ErrLoanAlreadyExists)

	unknownPatron := cmd
	unknownPatron.PatronExists = false
	spec.When("loan-1", unknownPatron, domain.DecideCheckOutLoan).ThenErrorIs(domain.ErrPatronNotFound)

	suspendedPatron := cmd
	suspendedPatron.PatronSuspended = true
	spec.When("loan-1", suspendedPatron, domain.DecideCheckOutLoan).ThenErrorIs(domain.ErrPatronSuspended)

	unavailableCopy := cmd
	unavailableCopy.CopyAvailable = false
	spec.When("loan-1", unavailableCopy, domain.DecideCheckOutLoan).ThenErrorIs(domain.ErrCopyNotAvailable)

	// Rule 18: an available copy that already has an active loan reservation cannot be checked out again.
	reservedCopy := cmd
	reservedCopy.CopyReserved = true
	spec.When("loan-1", reservedCopy, domain.DecideCheckOutLoan).ThenErrorIs(domain.ErrCopyNotAvailable)

	badDue := cmd
	badDue.DueAt = t0
	spec.When("loan-1", badDue, domain.DecideCheckOutLoan).ThenErrorIs(domain.ErrInvalidDueDate)
}

func TestReturnLoanAndLateFeeCalculation(t *testing.T) {
	checkedOutAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	due := checkedOutAt.Add(14 * 24 * time.Hour)
	checkedOut := eventsv1.LoanCheckedOut{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", CheckedOutAt: checkedOutAt, DueAt: due,
	}
	spec := spectest.For(t, domain.InitialLoan, domain.EvolveLoan)

	returnedOnTime := due
	onTimeCmd := domain.ReturnLoan{LoanID: "loan-1", ReturnedAt: returnedOnTime, Condition: domain.ConditionIntact}
	spec.Given(checkedOut).When("loan-1", onTimeCmd, domain.DecideReturnLoan).
		Then(eventsv1.LoanReturned{
			LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", DueAt: due, ReturnedAt: returnedOnTime,
			Condition: domain.ConditionIntact, OverdueDays: 0, LateFeeCents: 0,
		}).ThenState(func(s domain.LoanState) {
		if s.Status != domain.LoanStatusReturned || s.OverdueDays != 0 || s.LateFeeCents != 0 {
			t.Fatalf("unexpected returned loan state: %+v", s)
		}
	})

	// Exactly one second past due is one overdue day at 50 cents.
	oneSecondLate := due.Add(time.Second)
	spec.Given(checkedOut).When("loan-1", domain.ReturnLoan{LoanID: "loan-1", ReturnedAt: oneSecondLate, Condition: domain.ConditionDamaged}, domain.DecideReturnLoan).
		Then(eventsv1.LoanReturned{
			LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", DueAt: due, ReturnedAt: oneSecondLate,
			Condition: domain.ConditionDamaged, OverdueDays: 1, LateFeeCents: 50,
		})

	// Exactly 24 hours past due is one day; one nanosecond more is two days.
	twentyFourHours := due.Add(24 * time.Hour)
	spec.Given(checkedOut).When("loan-1", domain.ReturnLoan{LoanID: "loan-1", ReturnedAt: twentyFourHours, Condition: domain.ConditionIntact}, domain.DecideReturnLoan).
		Then(eventsv1.LoanReturned{
			LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", DueAt: due, ReturnedAt: twentyFourHours,
			Condition: domain.ConditionIntact, OverdueDays: 1, LateFeeCents: 50,
		})
	overTwentyFour := twentyFourHours.Add(time.Nanosecond)
	spec.Given(checkedOut).When("loan-1", domain.ReturnLoan{LoanID: "loan-1", ReturnedAt: overTwentyFour, Condition: domain.ConditionIntact}, domain.DecideReturnLoan).
		Then(eventsv1.LoanReturned{
			LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", DueAt: due, ReturnedAt: overTwentyFour,
			Condition: domain.ConditionIntact, OverdueDays: 2, LateFeeCents: 100,
		})

	// Cap at 2,000 cents after 50 overdue days (40 days * 50 = 2000).
	fortyDays := due.Add(40 * 24 * time.Hour)
	days, fee := domain.CalculateOverdue(fortyDays, due)
	if days != 40 || fee != 2000 {
		t.Fatalf("expected 40 days and capped 2000 cents, got %d days and %d cents", days, fee)
	}
	fiftyDays := due.Add(50 * 24 * time.Hour)
	days, fee = domain.CalculateOverdue(fiftyDays, due)
	if days != 50 || fee != 2000 {
		t.Fatalf("expected 50 days and capped 2000 cents, got %d days and %d cents", days, fee)
	}
	notOverdueDays, notOverdueFee := domain.CalculateOverdue(due, due)
	if notOverdueDays != 0 || notOverdueFee != 0 {
		t.Fatalf("expected exact due time to be not overdue, got %d days and %d cents", notOverdueDays, notOverdueFee)
	}

	returnedEvent := eventsv1.LoanReturned{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", DueAt: due, ReturnedAt: oneSecondLate,
		Condition: domain.ConditionIntact, OverdueDays: 1, LateFeeCents: 50,
	}
	spec.Given(checkedOut, returnedEvent).When("loan-1", onTimeCmd, domain.DecideReturnLoan).
		ThenErrorIs(domain.ErrLoanAlreadyReturned)
	spec.When("loan-1", onTimeCmd, domain.DecideReturnLoan).ThenErrorIs(domain.ErrLoanNotFound)

	badCondition := domain.ReturnLoan{LoanID: "loan-1", ReturnedAt: due, Condition: "lost"}
	spec.Given(checkedOut).When("loan-1", badCondition, domain.DecideReturnLoan).
		ThenErrorIs(domain.ErrInvalidReturnCondition)

	beforeCheckout := checkedOutAt.Add(-time.Second)
	spec.Given(checkedOut).When("loan-1", domain.ReturnLoan{LoanID: "loan-1", ReturnedAt: beforeCheckout, Condition: domain.ConditionIntact}, domain.DecideReturnLoan).
		ThenErrorIs(domain.ErrInvalidReturnTime)
}

func TestLateFeeAndReturnAudit(t *testing.T) {
	t0 := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	assess := domain.AssessLateFee{LoanID: "loan-1", PatronID: "patron-1", AmountCents: 150, OverdueDays: 3, AssessedAt: t0}
	assessed := eventsv1.LateFeeAssessed{LoanID: "loan-1", PatronID: "patron-1", AmountCents: 150, OverdueDays: 3, AssessedAt: t0}
	lateFeeSpec := spectest.For(t, domain.InitialLateFee, domain.EvolveLateFee)

	lateFeeSpec.When("loan-1", assess, domain.DecideAssessLateFee).Then(assessed).ThenState(func(s domain.LateFeeState) {
		if !s.Exists || s.AmountCents != 150 || s.OverdueDays != 3 {
			t.Fatalf("unexpected late fee state: %+v", s)
		}
	})
	lateFeeSpec.Given(assessed).When("loan-1", assess, domain.DecideAssessLateFee).ThenNoEvents()
	conflict := assess
	conflict.AmountCents = 200
	lateFeeSpec.Given(assessed).When("loan-1", conflict, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrLateFeeConflict)
	zeroAmount := assess
	zeroAmount.AmountCents = 0
	lateFeeSpec.When("loan-1", zeroAmount, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFee)
	zeroDays := assess
	zeroDays.OverdueDays = 0
	lateFeeSpec.When("loan-1", zeroDays, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFee)
	negativeAmount := assess
	negativeAmount.AmountCents = -50
	lateFeeSpec.When("loan-1", negativeAmount, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFee)
	negativeDays := assess
	negativeDays.OverdueDays = -1
	lateFeeSpec.When("loan-1", negativeDays, domain.DecideAssessLateFee).ThenErrorIs(domain.ErrInvalidLateFee)

	record := domain.RecordReturnAudit{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", ReturnedAt: t0,
		Condition: domain.ConditionDamaged, OverdueDays: 3, LateFeeCents: 150,
	}
	recorded := eventsv1.ReturnAuditRecorded{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", ReturnedAt: t0,
		Condition: domain.ConditionDamaged, OverdueDays: 3, LateFeeCents: 150,
	}
	auditSpec := spectest.For(t, domain.InitialReturnAudit, domain.EvolveReturnAudit)
	auditSpec.When("loan-1", record, domain.DecideRecordReturnAudit).Then(recorded).ThenState(func(s domain.ReturnAuditState) {
		if !s.Exists || s.CopyID != "copy-1" || s.Condition != domain.ConditionDamaged || s.LateFeeCents != 150 {
			t.Fatalf("unexpected return audit state: %+v", s)
		}
	})
	auditSpec.Given(recorded).When("loan-1", record, domain.DecideRecordReturnAudit).ThenNoEvents()
	subMicrosecondDuplicate := record
	subMicrosecondDuplicate.ReturnedAt = t0.Add(250 * time.Nanosecond)
	auditSpec.Given(recorded).When("loan-1", subMicrosecondDuplicate, domain.DecideRecordReturnAudit).ThenNoEvents()
	auditConflict := record
	auditConflict.LateFeeCents = 200
	auditSpec.Given(recorded).When("loan-1", auditConflict, domain.DecideRecordReturnAudit).ThenErrorIs(domain.ErrReturnAuditConflict)
}

func TestPolicies(t *testing.T) {
	checkedOut := eventsv1.LoanCheckedOut{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1",
		CheckedOutAt: time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC),
		DueAt:        time.Date(2026, 1, 24, 9, 0, 0, 0, time.UTC),
	}
	mark := domain.CheckoutCopyPolicy(checkedOut)
	if mark.CopyID != "copy-1" || mark.LoanID != "loan-1" || !mark.MarkedAt.Equal(checkedOut.CheckedOutAt) {
		t.Fatalf("unexpected checkout policy command: %+v", mark)
	}

	returnedAt := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	baseReturn := eventsv1.LoanReturned{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1",
		DueAt: dueAt, ReturnedAt: returnedAt, Condition: domain.ConditionIntact,
		OverdueDays: 0, LateFeeCents: 0,
	}

	disposition := domain.CopyDispositionPolicy(baseReturn)
	if disposition.Restock == nil || disposition.Quarantine != nil || disposition.Restock.CopyID != "copy-1" {
		t.Fatalf("expected intact return to restock, got %+v", disposition)
	}
	damaged := baseReturn
	damaged.Condition = domain.ConditionDamaged
	disposition = domain.CopyDispositionPolicy(damaged)
	if disposition.Quarantine == nil || disposition.Restock != nil || disposition.Quarantine.CopyID != "copy-1" {
		t.Fatalf("expected damaged return to quarantine, got %+v", disposition)
	}

	if _, ok := domain.LateFeePolicy(baseReturn); ok {
		t.Fatal("expected non-overdue return to skip late fee")
	}
	overdue := damaged
	overdue.OverdueDays = 3
	overdue.LateFeeCents = 150
	fee, ok := domain.LateFeePolicy(overdue)
	if !ok || fee.LoanID != "loan-1" || fee.PatronID != "patron-1" || fee.AmountCents != 150 || fee.OverdueDays != 3 || !fee.AssessedAt.Equal(returnedAt) {
		t.Fatalf("unexpected late fee policy result: %+v ok=%v", fee, ok)
	}

	audit := domain.ReturnAuditPolicy(overdue)
	if audit.LoanID != "loan-1" || audit.CopyID != "copy-1" || audit.PatronID != "patron-1" || audit.Condition != domain.ConditionDamaged || audit.OverdueDays != 3 || audit.LateFeeCents != 150 || !audit.ReturnedAt.Equal(returnedAt) {
		t.Fatalf("unexpected return audit policy command: %+v", audit)
	}
}

func TestPolicyDrivenTransitions(t *testing.T) {
	t0 := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t1.Add(time.Hour)
	added := eventsv1.CopyAdded{CopyID: "copy-1", Title: "Book", AddedAt: t0}
	marked := eventsv1.CopyMarkedOnLoan{CopyID: "copy-1", LoanID: "loan-1", MarkedAt: t1}
	checkedOut := eventsv1.LoanCheckedOut{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", CheckedOutAt: t1, DueAt: t1.Add(14 * 24 * time.Hour),
	}
	checkoutCmd := domain.CheckoutCopyPolicy(checkedOut)
	if checkoutCmd.CopyID != "copy-1" || checkoutCmd.LoanID != "loan-1" || !checkoutCmd.MarkedAt.Equal(t1) {
		t.Fatalf("unexpected checkout policy command: %+v", checkoutCmd)
	}
	copySpec := spectest.For(t, domain.InitialCopy, domain.EvolveCopy)
	copySpec.Given(added).When("copy-1", checkoutCmd, domain.DecideMarkCopyOnLoan).Then(marked)

	intact := eventsv1.LoanReturned{
		LoanID: "loan-1", CopyID: "copy-1", PatronID: "patron-1", DueAt: checkedOut.DueAt,
		ReturnedAt: t2, Condition: domain.ConditionIntact, OverdueDays: 0, LateFeeCents: 0,
	}
	disposition := domain.CopyDispositionPolicy(intact)
	if disposition.Restock == nil || disposition.Quarantine != nil {
		t.Fatalf("expected intact return to restock, got %+v", disposition)
	}
	copySpec.Given(added, marked).When("copy-1", *disposition.Restock, domain.DecideRestockCopy).
		Then(eventsv1.CopyRestocked{CopyID: "copy-1", LoanID: "loan-1", RestockedAt: t2})

	damaged := intact
	damaged.Condition = domain.ConditionDamaged
	disposition = domain.CopyDispositionPolicy(damaged)
	if disposition.Quarantine == nil || disposition.Restock != nil {
		t.Fatalf("expected damaged return to quarantine, got %+v", disposition)
	}
	copySpec.Given(added, marked).When("copy-1", *disposition.Quarantine, domain.DecideQuarantineCopy).
		Then(eventsv1.CopyQuarantined{CopyID: "copy-1", LoanID: "loan-1", QuarantinedAt: t2})

	overdue := damaged
	overdue.OverdueDays = 3
	overdue.LateFeeCents = 150
	fee, ok := domain.LateFeePolicy(overdue)
	if !ok {
		t.Fatal("expected overdue return to dispatch late fee")
	}
	lateFeeSpec := spectest.For(t, domain.InitialLateFee, domain.EvolveLateFee)
	lateFeeSpec.When("loan-1", fee, domain.DecideAssessLateFee).
		Then(eventsv1.LateFeeAssessed{
			LoanID: "loan-1", PatronID: "patron-1", AmountCents: 150, OverdueDays: 3, AssessedAt: t2,
		})
	if _, ok := domain.LateFeePolicy(intact); ok {
		t.Fatal("expected non-overdue return to skip late fee")
	}
}

var dueAt = time.Date(2026, 1, 24, 9, 0, 0, 0, time.UTC)
