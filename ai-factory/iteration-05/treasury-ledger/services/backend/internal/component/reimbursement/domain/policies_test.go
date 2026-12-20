package domain

import (
	"testing"
	"time"
)

func TestRule1And13ExpenseApprovedPolicyKeysByExpenseID(t *testing.T) {
	approvedAt := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)
	notice := ApprovedExpenseNotice{
		ExpenseID:  "exp-42",
		EmployeeID: "emp-7",
		ApproverID: "fin-9",
		Currency:   "GBP",
		TotalCents: 4_200,
		CostCenter: "CC-ENG-100",
		ApprovedAt: approvedAt,
	}
	cmd := ExpenseApprovedPolicy(notice)
	if cmd.ReimbursementID != "exp-42" {
		t.Fatalf("ReimbursementID = %q, want exp-42", cmd.ReimbursementID)
	}
	if cmd.ExpenseID != "exp-42" || cmd.EmployeeID != "emp-7" || cmd.Currency != "GBP" || cmd.AmountCents != 4_200 {
		t.Fatalf("unexpected RequestPayout translation: %+v", cmd)
	}
	if cmd.CostCenter != "CC-ENG-100" {
		t.Fatalf("CostCenter = %q, want CC-ENG-100", cmd.CostCenter)
	}
	if !cmd.RequestedAt.Equal(approvedAt) {
		t.Fatalf("RequestedAt = %v, want %v", cmd.RequestedAt, approvedAt)
	}
}

func TestRule14BankPayoutPolicyOutcomeMapping(t *testing.T) {
	occurredAt := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)
	succeeded := PayoutSucceededFromOutcome(PayoutOutcome{
		ReimbursementID: "exp-42",
		BankReference:   "bank-ref-1",
		OccurredAt:      occurredAt,
	})
	if succeeded.ReimbursementID != "exp-42" || succeeded.BankReference != "bank-ref-1" || !succeeded.SettledAt.Equal(occurredAt) {
		t.Fatalf("unexpected MarkPayoutSucceeded: %+v", succeeded)
	}
	failed := PayoutFailedFromOutcome(PayoutOutcome{
		ReimbursementID: "exp-42",
		FailureReason:   "insufficient funds",
		OccurredAt:      occurredAt,
	})
	if failed.ReimbursementID != "exp-42" || failed.FailureReason != "insufficient funds" || !failed.FailedAt.Equal(occurredAt) {
		t.Fatalf("unexpected MarkPayoutFailed: %+v", failed)
	}
}
