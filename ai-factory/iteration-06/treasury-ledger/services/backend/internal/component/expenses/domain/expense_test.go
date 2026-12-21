package domain

import (
	"reflect"
	"testing"

	"eventsalsa.dev/spectest"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

func validSubmit() SubmitExpense {
	return SubmitExpense{
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		Description: "Taxi to client",
		SubmittedAt: "2026-01-01T10:00:00Z",
	}
}

func submittedEvent() eventsv1.ExpenseSubmitted {
	c := validSubmit()
	return eventsv1.ExpenseSubmitted{
		ExpenseID:   c.ExpenseID,
		EmployeeID:  c.EmployeeID,
		AmountCents: c.AmountCents,
		Currency:    c.Currency,
		Description: c.Description,
		SubmittedAt: c.SubmittedAt,
	}
}

func validAttach() AttachReceipt {
	return AttachReceipt{
		ExpenseID:  "exp-1",
		EmployeeID: "emp-1",
		ReceiptID:  "rcpt-1",
		Filename:   "receipt.pdf",
		AttachedAt: "2026-01-01T11:00:00Z",
	}
}

func receiptAttachedEvent() eventsv1.ExpenseReceiptAttached {
	c := validAttach()
	return eventsv1.ExpenseReceiptAttached{
		ExpenseID:  c.ExpenseID,
		ReceiptID:  c.ReceiptID,
		Filename:   c.Filename,
		AttachedAt: c.AttachedAt,
	}
}

func validApprove() ApproveExpense {
	return ApproveExpense{
		ExpenseID:  "exp-1",
		ApproverID: "mgr-1",
		ApprovedAt: "2026-01-01T12:00:00Z",
	}
}

func approvedEvent() eventsv2.ExpenseApproved {
	return eventsv2.ExpenseApproved{
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "GENERAL",
		ApprovedAt:  "2026-01-01T12:00:00Z",
	}
}

func validReject() RejectExpense {
	return RejectExpense{
		ExpenseID:  "exp-1",
		ApproverID: "mgr-1",
		Reason:     "Missing receipt",
		RejectedAt: "2026-01-01T12:00:00Z",
	}
}

func rejectedEvent() eventsv1.ExpenseRejected {
	c := validReject()
	return eventsv1.ExpenseRejected{
		ExpenseID:  c.ExpenseID,
		ApproverID: c.ApproverID,
		Reason:     c.Reason,
		RejectedAt: c.RejectedAt,
	}
}

// Rule 1: SubmitExpense validates required fields, positive amount, and supported currency.
func TestExpenseRule1_SubmitValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*SubmitExpense)
		want   error
	}{
		{"empty expense id", func(c *SubmitExpense) { c.ExpenseID = "" }, ErrInvalidExpenseID},
		{"blank expense id", func(c *SubmitExpense) { c.ExpenseID = "  " }, ErrInvalidExpenseID},
		{"empty employee id", func(c *SubmitExpense) { c.EmployeeID = "" }, ErrInvalidEmployeeID},
		{"empty description", func(c *SubmitExpense) { c.Description = "" }, ErrDescriptionRequired},
		{"zero amount", func(c *SubmitExpense) { c.AmountCents = 0 }, ErrAmountMustBePositive},
		{"negative amount", func(c *SubmitExpense) { c.AmountCents = -1 }, ErrAmountMustBePositive},
		{"unsupported currency", func(c *SubmitExpense) { c.Currency = "JPY" }, ErrUnsupportedCurrency},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validSubmit()
			tc.mutate(&cmd)
			spectest.For(t, Initial, Evolve).
				When("exp-1", cmd, DecideSubmitExpense).
				ThenErrorIs(tc.want)
		})
	}

	for _, currency := range []string{"USD", "EUR", "GBP"} {
		t.Run("accepts "+currency, func(t *testing.T) {
			cmd := validSubmit()
			cmd.Currency = currency
			want := submittedEvent()
			want.Currency = currency
			spectest.For(t, Initial, Evolve).
				When("exp-1", cmd, DecideSubmitExpense).
				Then(want)
		})
	}
}

// Rule 2: SubmitExpense succeeds only on an uninitialized stream; identical replay is a no-op,
// conflicting fields reject with ErrExpenseAlreadySubmitted.
func TestExpenseRule2_SubmitIdempotencyAndConflict(t *testing.T) {
	t.Run("fresh stream emits ExpenseSubmitted", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("exp-1", validSubmit(), DecideSubmitExpense).
			Then(submittedEvent())
	})

	t.Run("identical submission is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", validSubmit(), DecideSubmitExpense).
			ThenNoEvents()
	})

	conflicts := []struct {
		name   string
		mutate func(*SubmitExpense)
	}{
		{"different employee", func(c *SubmitExpense) { c.EmployeeID = "emp-2" }},
		{"different amount", func(c *SubmitExpense) { c.AmountCents = 12501 }},
		{"different currency", func(c *SubmitExpense) { c.Currency = "EUR" }},
		{"different description", func(c *SubmitExpense) { c.Description = "Other" }},
	}
	for _, tc := range conflicts {
		t.Run("conflicting "+tc.name, func(t *testing.T) {
			cmd := validSubmit()
			tc.mutate(&cmd)
			spectest.For(t, Initial, Evolve).
				Given(submittedEvent()).
				When("exp-1", cmd, DecideSubmitExpense).
				ThenErrorIs(ErrExpenseAlreadySubmitted)
		})
	}
}

// Rule 3: AttachReceipt requires an existing Submitted expense, matching employee, receipt id, and filename.
func TestExpenseRule3_AttachReceiptValidation(t *testing.T) {
	t.Run("missing expense", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("exp-1", validAttach(), DecideAttachReceipt).
			ThenErrorIs(ErrExpenseNotFound)
	})

	t.Run("approved expense is not pending", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), approvedEvent()).
			When("exp-1", validAttach(), DecideAttachReceipt).
			ThenErrorIs(ErrExpenseNotPending)
	})

	cases := []struct {
		name   string
		mutate func(*AttachReceipt)
		want   error
	}{
		{"wrong employee", func(c *AttachReceipt) { c.EmployeeID = "emp-2" }, ErrWrongEmployee},
		{"empty receipt id", func(c *AttachReceipt) { c.ReceiptID = "" }, ErrInvalidReceiptID},
		{"blank receipt id", func(c *AttachReceipt) { c.ReceiptID = "  " }, ErrInvalidReceiptID},
		{"empty filename", func(c *AttachReceipt) { c.Filename = "" }, ErrFilenameRequired},
		{"blank filename", func(c *AttachReceipt) { c.Filename = "  " }, ErrFilenameRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validAttach()
			tc.mutate(&cmd)
			spectest.For(t, Initial, Evolve).
				Given(submittedEvent()).
				When("exp-1", cmd, DecideAttachReceipt).
				ThenErrorIs(tc.want)
		})
	}

	t.Run("valid receipt attaches", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", validAttach(), DecideAttachReceipt).
			Then(receiptAttachedEvent())
	})
}

// Rule 4: Re-attaching an already recorded receipt_id on a Submitted expense is a no-op.
func TestExpenseRule4_AttachReceiptIdempotency(t *testing.T) {
	t.Run("same receipt id is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), receiptAttachedEvent()).
			When("exp-1", validAttach(), DecideAttachReceipt).
			ThenNoEvents()
	})

	t.Run("same receipt id with different filename is still a no-op", func(t *testing.T) {
		cmd := validAttach()
		cmd.Filename = "receipt-v2.pdf"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), receiptAttachedEvent()).
			When("exp-1", cmd, DecideAttachReceipt).
			ThenNoEvents()
	})

	t.Run("new receipt id attaches another receipt", func(t *testing.T) {
		cmd := validAttach()
		cmd.ReceiptID = "rcpt-2"
		want := receiptAttachedEvent()
		want.ReceiptID = "rcpt-2"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), receiptAttachedEvent()).
			When("exp-1", cmd, DecideAttachReceipt).
			Then(want)
	})
}

// Rule 5: ApproveExpense requires an existing expense, non-empty approver, no self-approval,
// and rejects rejected expenses.
func TestExpenseRule5_ApproveValidation(t *testing.T) {
	t.Run("missing expense", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("exp-1", validApprove(), DecideApproveExpense).
			ThenErrorIs(ErrExpenseNotFound)
	})

	t.Run("empty approver id", func(t *testing.T) {
		cmd := validApprove()
		cmd.ApproverID = ""
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", cmd, DecideApproveExpense).
			ThenErrorIs(ErrInvalidApproverID)
	})

	t.Run("self approval forbidden", func(t *testing.T) {
		cmd := validApprove()
		cmd.ApproverID = "emp-1"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", cmd, DecideApproveExpense).
			ThenErrorIs(ErrSelfApprovalForbidden)
	})

	t.Run("already rejected", func(t *testing.T) {
		cmd := validApprove()
		cmd.ApproverID = "mgr-2"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), rejectedEvent()).
			When("exp-1", cmd, DecideApproveExpense).
			ThenErrorIs(ErrExpenseAlreadyRejected)
	})

	t.Run("valid approval emits ExpenseApproved", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", validApprove(), DecideApproveExpense).
			Then(approvedEvent())
	})
}

// Rule 6: ApproveExpense is a no-op for the same approver and rejects a different approver.
func TestExpenseRule6_ApproveIdempotencyAndConflict(t *testing.T) {
	t.Run("same approver is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), approvedEvent()).
			When("exp-1", validApprove(), DecideApproveExpense).
			ThenNoEvents()
	})

	t.Run("different approver rejects", func(t *testing.T) {
		cmd := validApprove()
		cmd.ApproverID = "mgr-2"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), approvedEvent()).
			When("exp-1", cmd, DecideApproveExpense).
			ThenErrorIs(ErrExpenseAlreadyApproved)
	})
}

// Rule 7: RejectExpense requires existing expense, approver, reason, no self-approval,
// and rejects approved expenses.
func TestExpenseRule7_RejectValidation(t *testing.T) {
	t.Run("missing expense", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			When("exp-1", validReject(), DecideRejectExpense).
			ThenErrorIs(ErrExpenseNotFound)
	})

	t.Run("empty approver id", func(t *testing.T) {
		cmd := validReject()
		cmd.ApproverID = "  "
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", cmd, DecideRejectExpense).
			ThenErrorIs(ErrInvalidApproverID)
	})

	t.Run("blank reason", func(t *testing.T) {
		cmd := validReject()
		cmd.Reason = "   "
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", cmd, DecideRejectExpense).
			ThenErrorIs(ErrRejectionReasonRequired)
	})

	t.Run("self approval forbidden", func(t *testing.T) {
		cmd := validReject()
		cmd.ApproverID = "emp-1"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", cmd, DecideRejectExpense).
			ThenErrorIs(ErrSelfApprovalForbidden)
	})

	t.Run("already approved", func(t *testing.T) {
		cmd := validReject()
		cmd.ApproverID = "mgr-2"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), approvedEvent()).
			When("exp-1", cmd, DecideRejectExpense).
			ThenErrorIs(ErrExpenseAlreadyApproved)
	})

	t.Run("valid rejection emits ExpenseRejected", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent()).
			When("exp-1", validReject(), DecideRejectExpense).
			Then(rejectedEvent())
	})
}

// Rule 8: RejectExpense is a no-op for the same approver and rejects a different approver.
func TestExpenseRule8_RejectIdempotencyAndConflict(t *testing.T) {
	t.Run("same approver is an idempotent no-op", func(t *testing.T) {
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), rejectedEvent()).
			When("exp-1", validReject(), DecideRejectExpense).
			ThenNoEvents()
	})

	t.Run("different approver rejects", func(t *testing.T) {
		cmd := validReject()
		cmd.ApproverID = "mgr-2"
		spectest.For(t, Initial, Evolve).
			Given(submittedEvent(), rejectedEvent()).
			When("exp-1", cmd, DecideRejectExpense).
			ThenErrorIs(ErrExpenseAlreadyRejected)
	})
}

// Rule 9: Event replay from a snapshot tail is deterministic.
func TestExpenseRule9_TailReplayIsDeterministic(t *testing.T) {
	events := []Event{submittedEvent(), receiptAttachedEvent(), approvedEvent()}
	replayed := Initial("exp-1")
	for _, event := range events {
		replayed = Evolve(replayed, event)
	}

	snapshot := Evolve(Initial("exp-1"), events[0])
	tailReplayed := Evolve(snapshot, events[1])
	tailReplayed = Evolve(tailReplayed, events[2])

	if !reflect.DeepEqual(replayed, tailReplayed) {
		t.Fatalf("tail replay mismatch:\n full: %#v\n tail: %#v", replayed, tailReplayed)
	}
}
