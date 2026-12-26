package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

func TestOverdueCalculationCeiling(t *testing.T) {
	due := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		returned time.Time
		wantDays int64
		wantFee  int64
	}{
		{"before due", due.Add(-time.Hour), 0, 0},
		{"exact due", due, 0, 0},
		{"1 minute late", due.Add(time.Minute), 1, 50},
		{"exact 24 hours late", due.Add(24 * time.Hour), 1, 50},
		{"25 hours late (ceiling -> 2 days)", due.Add(25 * time.Hour), 2, 100},
		{"48 hours late", due.Add(48 * time.Hour), 2, 100},
		{"48h 1s late (ceiling -> 3 days)", due.Add(48*time.Hour + time.Second), 3, 150},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			days := domain.CalculateOverdueDays(due, tc.returned)
			if days != tc.wantDays {
				t.Fatalf("CalculateOverdueDays = %d, want %d", days, tc.wantDays)
			}
			fee := domain.CalculateLateFeeCents(days)
			if fee != tc.wantFee {
				t.Fatalf("CalculateLateFeeCents = %d, want %d", fee, tc.wantFee)
			}
		})
	}
}

func TestLoanAndReturnPolicySpec(t *testing.T) {
	borrowedAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	defaultDue := borrowedAt.Add(domain.DefaultLoanDuration)
	spec := spectest.For(t, domain.InitialLoan, domain.EvolveLoan)

	// Rule 11: Default 14-day loan period.
	opened := eventsv1.LoanOpened{
		LoanID:     "loan-1",
		CopyID:     "copy-1",
		PatronID:   "patron-1",
		BorrowedAt: borrowedAt,
		DueAt:      defaultDue,
	}
	spec.When("loan-1", domain.OpenLoan{
		LoanID:     "loan-1",
		CopyID:     "copy-1",
		PatronID:   "patron-1",
		BorrowedAt: borrowedAt,
	}, domain.DecideOpenLoan).Then(opened)

	// Rule 11: Blank IDs rejected.
	for _, tc := range []domain.OpenLoan{
		{LoanID: "  ", CopyID: "copy-1", PatronID: "patron-1", BorrowedAt: borrowedAt},
		{LoanID: "loan-1", CopyID: "  ", PatronID: "patron-1", BorrowedAt: borrowedAt},
		{LoanID: "loan-1", CopyID: "copy-1", PatronID: "  ", BorrowedAt: borrowedAt},
	} {
		spec.When("loan-1", tc, domain.DecideOpenLoan).ThenErrorIs(domain.ErrInvalidLoanInput)
	}

	// Rule 11-12: Re-open active loan matching = no-op; mismatch = ErrCopyNotAvailable.
	spec.Given(opened).When("loan-1", domain.OpenLoan{
		LoanID:     "loan-1",
		CopyID:     "copy-1",
		PatronID:   "patron-1",
		BorrowedAt: borrowedAt,
	}, domain.DecideOpenLoan).ThenNoEvents()

	spec.Given(opened).When("loan-1", domain.OpenLoan{
		LoanID:     "loan-1",
		CopyID:     "copy-2",
		PatronID:   "patron-1",
		BorrowedAt: borrowedAt,
	}, domain.DecideOpenLoan).ThenErrorIs(domain.ErrCopyNotAvailable)

	// Rule 11: Embedded NUL byte rejected.
	spec.When("loan-1", domain.OpenLoan{
		LoanID:     "l\x00bad",
		CopyID:     "copy-1",
		PatronID:   "patron-1",
		BorrowedAt: borrowedAt,
	}, domain.DecideOpenLoan).ThenErrorIs(domain.ErrInvalidLoanInput)

	// Rule 11: due_at <= borrowed_at rejected.
	spec.When("loan-1", domain.OpenLoan{
		LoanID:     "loan-1",
		CopyID:     "copy-1",
		PatronID:   "patron-1",
		BorrowedAt: borrowedAt,
		DueAt:      &borrowedAt,
	}, domain.DecideOpenLoan).ThenErrorIs(domain.ErrInvalidLoanInput)

	// Rule 13: Unknown loan and invalid condition rejected.
	spec.When("loan-missing", domain.ReturnLoan{
		LoanID:     "loan-missing",
		Condition:  domain.ConditionIntact,
		ReturnedAt: defaultDue,
	}, domain.DecideReturnLoan).ThenErrorIs(domain.ErrLoanNotFound)

	spec.Given(opened).When("loan-1", domain.ReturnLoan{
		LoanID:     "loan-1",
		Condition:  "lost",
		ReturnedAt: defaultDue,
	}, domain.DecideReturnLoan).ThenErrorIs(domain.ErrInvalidReturnCondition)

	// Rule 14-16: Damaged and overdue (25 hours late -> 2 days).
	returnedLate := defaultDue.Add(25 * time.Hour)
	evDamagedOverdue := eventsv1.LoanReturned{
		LoanID:      "loan-1",
		CopyID:      "copy-1",
		PatronID:    "patron-1",
		DueAt:       defaultDue,
		ReturnedAt:  returnedLate,
		Condition:   domain.ConditionDamaged,
		OverdueDays: 2,
	}
	spec.Given(opened).When("loan-1", domain.ReturnLoan{
		LoanID:     "loan-1",
		Condition:  domain.ConditionDamaged,
		ReturnedAt: returnedLate,
	}, domain.DecideReturnLoan).Then(evDamagedOverdue)

	// Returning already returned loan rejected, and re-opening returned loan rejected.
	spec.Given(opened, evDamagedOverdue).When("loan-1", domain.ReturnLoan{
		LoanID:     "loan-1",
		Condition:  domain.ConditionIntact,
		ReturnedAt: returnedLate.Add(time.Hour),
	}, domain.DecideReturnLoan).ThenErrorIs(domain.ErrLoanAlreadyReturned)

	spec.Given(opened, evDamagedOverdue).When("loan-1", domain.OpenLoan{
		LoanID:     "loan-1",
		CopyID:     "copy-1",
		PatronID:   "patron-1",
		BorrowedAt: returnedLate.Add(time.Hour),
	}, domain.DecideOpenLoan).ThenErrorIs(domain.ErrLoanAlreadyReturned)

	// Policy fan-out: damaged + overdue produces AuditEntry, QuarantineCopy, AssessLateFee.
	cmds := domain.LoanReturnPolicy(evDamagedOverdue)
	if len(cmds) != 3 {
		t.Fatalf("expected 3 policy commands for damaged+overdue, got %d: %#v", len(cmds), cmds)
	}
	if _, ok := cmds[0].(domain.RecordAuditEntry); !ok {
		t.Fatalf("expected RecordAuditEntry first, got %T", cmds[0])
	}
	if _, ok := cmds[1].(domain.QuarantineCopy); !ok {
		t.Fatalf("expected QuarantineCopy second, got %T", cmds[1])
	}
	feeCmd, ok := cmds[2].(domain.AssessLateFee)
	if !ok {
		t.Fatalf("expected AssessLateFee third, got %T", cmds[2])
	}
	if feeCmd.OverdueDays != 2 || feeCmd.AmountCents != 100 {
		t.Fatalf("unexpected late fee command: %+v", feeCmd)
	}

	// Policy fan-out: intact + on-time produces AuditEntry, RestockCopy (no fee).
	intactCmds := domain.LoanReturnPolicy(eventsv1.LoanReturned{
		LoanID:      "loan-2",
		CopyID:      "copy-2",
		PatronID:    "patron-1",
		DueAt:       defaultDue,
		ReturnedAt:  defaultDue,
		Condition:   domain.ConditionIntact,
		OverdueDays: 0,
	})
	if len(intactCmds) != 2 {
		t.Fatalf("expected 2 policy commands for intact on-time, got %d", len(intactCmds))
	}
	if _, ok := intactCmds[0].(domain.RecordAuditEntry); !ok {
		t.Fatalf("expected RecordAuditEntry, got %T", intactCmds[0])
	}
	if _, ok := intactCmds[1].(domain.RestockCopy); !ok {
		t.Fatalf("expected RestockCopy, got %T", intactCmds[1])
	}

	// Policy fan-out: damaged + on-time produces AuditEntry, QuarantineCopy (no fee).
	damagedOnTime := domain.LoanReturnPolicy(eventsv1.LoanReturned{
		LoanID:      "loan-3",
		CopyID:      "copy-3",
		PatronID:    "patron-1",
		DueAt:       defaultDue,
		ReturnedAt:  defaultDue,
		Condition:   domain.ConditionDamaged,
		OverdueDays: 0,
	})
	if len(damagedOnTime) != 2 {
		t.Fatalf("expected 2 policy commands for damaged on-time, got %d", len(damagedOnTime))
	}
	if _, ok := damagedOnTime[1].(domain.QuarantineCopy); !ok {
		t.Fatalf("expected QuarantineCopy, got %T", damagedOnTime[1])
	}

	// Policy fan-out: intact + overdue produces AuditEntry, RestockCopy, AssessLateFee.
	intactOverdue := domain.LoanReturnPolicy(eventsv1.LoanReturned{
		LoanID:      "loan-4",
		CopyID:      "copy-4",
		PatronID:    "patron-1",
		DueAt:       defaultDue,
		ReturnedAt:  defaultDue.Add(time.Hour),
		Condition:   domain.ConditionIntact,
		OverdueDays: 1,
	})
	if len(intactOverdue) != 3 {
		t.Fatalf("expected 3 policy commands for intact overdue, got %d", len(intactOverdue))
	}
	if _, ok := intactOverdue[1].(domain.RestockCopy); !ok {
		t.Fatalf("expected RestockCopy, got %T", intactOverdue[1])
	}
	fee4, ok := intactOverdue[2].(domain.AssessLateFee)
	if !ok || fee4.LateFeeID != domain.DeterministicID("late_fee", "loan-4") || fee4.AmountCents != 50 {
		t.Fatalf("unexpected late fee command: %#v", intactOverdue[2])
	}
}
