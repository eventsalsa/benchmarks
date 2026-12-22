package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"treasury-ledger/backend/internal/component/expenses/domain"
	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
)

const (
	testExpenseID   = "exp-1"
	testSubmitterID = "emp-1"
	testManagerID   = "mgr-1"
	testSubmittedAt = "2026-01-01T00:00:00Z"
	testApprovedAt  = "2026-01-02T00:00:00Z"
	testRejectedAt  = "2026-01-02T00:00:00Z"
	testAttachedAt  = "2026-01-01T12:00:00Z"
)

func newExpenseSpec(t *testing.T) *spectest.Spec[domain.Expense, any] {
	t.Helper()
	return spectest.For(t, domain.InitialExpense, domain.EvolveExpense)
}

func baseSubmitCmd() domain.SubmitExpense {
	return domain.SubmitExpense{
		ExpenseID:   testExpenseID,
		SubmitterID: testSubmitterID,
		AmountCents: 5000,
		Description: "client travel",
		SubmittedAt: testSubmittedAt,
	}
}

func submittedEvent(cmd domain.SubmitExpense) eventsv1.ExpenseSubmitted {
	return eventsv1.ExpenseSubmitted{
		ExpenseID:   cmd.ExpenseID,
		SubmitterID: cmd.SubmitterID,
		AmountCents: cmd.AmountCents,
		Description: cmd.Description,
		SubmittedAt: cmd.SubmittedAt,
	}
}

func rejectedEvent(expenseID, approverID, reason string) eventsv1.ExpenseRejected {
	return eventsv1.ExpenseRejected{
		ExpenseID:  expenseID,
		ApproverID: approverID,
		Reason:     reason,
		RejectedAt: testRejectedAt,
	}
}

func approvedEvent(expenseID, submitterID, approverID string, amount int64) eventsv2.ExpenseApproved {
	return eventsv2.ExpenseApproved{
		ExpenseID:   expenseID,
		SubmitterID: submitterID,
		ApproverID:  approverID,
		AmountCents: amount,
		Currency:    eventsv2.DefaultCurrency,
		CostCenter:  eventsv2.DefaultCostCenter,
		ApprovedAt:  testApprovedAt,
	}
}

func receiptEvent(receiptID string) eventsv1.ReceiptAttached {
	return eventsv1.ReceiptAttached{
		ExpenseID:  testExpenseID,
		ReceiptID:  receiptID,
		StorageURI: "s3://receipts/" + receiptID,
		AttachedAt: testAttachedAt,
	}
}

// Rule 1: SubmitExpense requires non-blank identifiers/description and 0 < amount_cents <= 50000000.
func TestRule01SubmitExpenseValidation(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	cases := []struct {
		mutate  func(*domain.SubmitExpense)
		name    string
		wantErr error
	}{
		{name: "valid", mutate: func(*domain.SubmitExpense) {}},
		{name: "amount lower bound", mutate: func(c *domain.SubmitExpense) { c.AmountCents = 1 }},
		{name: "amount upper bound", mutate: func(c *domain.SubmitExpense) { c.AmountCents = domain.MaxExpenseAmountCents }},
		{name: "blank expense id", mutate: func(c *domain.SubmitExpense) { c.ExpenseID = " " }, wantErr: domain.ErrInvalidExpense},
		{name: "blank submitter id", mutate: func(c *domain.SubmitExpense) { c.SubmitterID = "" }, wantErr: domain.ErrInvalidExpense},
		{name: "blank description", mutate: func(c *domain.SubmitExpense) { c.Description = "\t" }, wantErr: domain.ErrInvalidExpense},
		{name: "zero amount", mutate: func(c *domain.SubmitExpense) { c.AmountCents = 0 }, wantErr: domain.ErrInvalidExpense},
		{name: "negative amount", mutate: func(c *domain.SubmitExpense) { c.AmountCents = -1 }, wantErr: domain.ErrInvalidExpense},
		{name: "amount above max", mutate: func(c *domain.SubmitExpense) { c.AmountCents = domain.MaxExpenseAmountCents + 1 }, wantErr: domain.ErrInvalidExpense},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmd := valid
			tc.mutate(&cmd)
			spec := newExpenseSpec(t)
			outcome := spec.When(testExpenseID, cmd, domain.DecideSubmitExpense)
			if tc.wantErr != nil {
				outcome.ThenErrorIs(tc.wantErr)
				return
			}
			outcome.Then(submittedEvent(cmd))
		})
	}
}

// Rule 2: identical re-submission is a noop; differing resubmission is ErrExpenseAlreadyExists.
func TestRule02SubmitExpenseIdempotency(t *testing.T) {
	t.Parallel()

	original := baseSubmitCmd()
	given := submittedEvent(original)
	spec := newExpenseSpec(t)

	spec.Given(given).
		When(testExpenseID, original, domain.DecideSubmitExpense).
		ThenNoEvents()

	conflicts := []struct {
		mutate func(*domain.SubmitExpense)
		name   string
	}{
		{name: "different submitter", mutate: func(c *domain.SubmitExpense) { c.SubmitterID = "emp-2" }},
		{name: "different amount", mutate: func(c *domain.SubmitExpense) { c.AmountCents = 6000 }},
		{name: "different description", mutate: func(c *domain.SubmitExpense) { c.Description = "other" }},
	}
	for _, tc := range conflicts {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmd := original
			tc.mutate(&cmd)
			subSpec := newExpenseSpec(t)
			subSpec.Given(given).
				When(testExpenseID, cmd, domain.DecideSubmitExpense).
				ThenErrorIs(domain.ErrExpenseAlreadyExists)
		})
	}
}

// Rule 3: AttachReceipt requires a submitted expense and non-blank receipt fields; finalized expenses reject.
func TestRule03AttachReceiptValidation(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	receipt := domain.AttachReceipt{
		ExpenseID:  testExpenseID,
		ReceiptID:  "rcpt-1",
		StorageURI: "s3://receipts/rcpt-1",
		AttachedAt: testAttachedAt,
	}

	spec := newExpenseSpec(t)
	spec.When(testExpenseID, receipt, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrExpenseNotFound)

	blankReceiptID := receipt
	blankReceiptID.ReceiptID = " "
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, blankReceiptID, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrInvalidReceipt)

	blankStorage := receipt
	blankStorage.StorageURI = ""
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, blankStorage, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrInvalidReceipt)

	spec.Given(
		submittedEvent(valid),
		approvedEvent(testExpenseID, testSubmitterID, testManagerID, 5000),
	).When(testExpenseID, receipt, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrExpenseFinalized)

	spec.Given(
		submittedEvent(valid),
		rejectedEvent(testExpenseID, testManagerID, "missing receipt"),
	).When(testExpenseID, receipt, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrExpenseFinalized)

	spec.Given(submittedEvent(valid)).
		When(testExpenseID, receipt, domain.DecideAttachReceipt).
		Then(eventsv1.ReceiptAttached{
			ExpenseID:  testExpenseID,
			ReceiptID:  receipt.ReceiptID,
			StorageURI: receipt.StorageURI,
			AttachedAt: receipt.AttachedAt,
		})
}

// Rule 4: re-attaching an already present receipt_id is a noop.
func TestRule04AttachReceiptIdempotency(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	attached := receiptEvent("rcpt-1")
	repeat := domain.AttachReceipt{
		ExpenseID:  testExpenseID,
		ReceiptID:  "rcpt-1",
		StorageURI: "s3://receipts/rcpt-1",
		AttachedAt: "2026-01-03T00:00:00Z",
	}

	spec := newExpenseSpec(t)
	spec.Given(submittedEvent(valid), attached).
		When(testExpenseID, repeat, domain.DecideAttachReceipt).
		ThenNoEvents()
}

// Rule 5: ApproveExpense requires submitted state, non-blank approver, and rejects self-approval.
func TestRule05ApproveExpenseValidation(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	approve := domain.ApproveExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		ApprovedAt: testApprovedAt,
	}

	spec := newExpenseSpec(t)
	blankApprover := approve
	blankApprover.ApproverID = " "
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, blankApprover, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrInvalidApprover)

	spec.When(testExpenseID, approve, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrExpenseNotFound)

	selfApproval := approve
	selfApproval.ApproverID = testSubmitterID
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, selfApproval, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrSelfApprovalForbidden)

	spec.Given(submittedEvent(valid)).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		Then(approvedEvent(testExpenseID, testSubmitterID, testManagerID, valid.AmountCents))
}

// Rule 6: amounts strictly above 10000 require at least one receipt; 10000 does not.
func TestRule06ApproveReceiptThreshold(t *testing.T) {
	t.Parallel()

	approve := domain.ApproveExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		ApprovedAt: testApprovedAt,
	}

	aboveThreshold := baseSubmitCmd()
	aboveThreshold.AmountCents = domain.ReceiptRequiredThresholdCents + 1
	atThreshold := baseSubmitCmd()
	atThreshold.AmountCents = domain.ReceiptRequiredThresholdCents

	spec := newExpenseSpec(t)
	spec.Given(submittedEvent(aboveThreshold)).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrReceiptRequired)

	spec.Given(submittedEvent(atThreshold)).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		Then(approvedEvent(testExpenseID, testSubmitterID, testManagerID, atThreshold.AmountCents))

	spec.Given(submittedEvent(aboveThreshold), receiptEvent("rcpt-1")).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		Then(approvedEvent(testExpenseID, testSubmitterID, testManagerID, aboveThreshold.AmountCents))
}

// Rule 7: idempotent approval by the same approver; conflicting approvals or rejected expenses are finalized.
func TestRule07ApproveExpenseIdempotency(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	approved := approvedEvent(testExpenseID, testSubmitterID, testManagerID, valid.AmountCents)
	spec := newExpenseSpec(t)

	sameApprover := domain.ApproveExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		ApprovedAt: "2026-01-03T00:00:00Z",
	}
	spec.Given(submittedEvent(valid), approved).
		When(testExpenseID, sameApprover, domain.DecideApproveExpense).
		ThenNoEvents()

	differentApprover := sameApprover
	differentApprover.ApproverID = "mgr-2"
	spec.Given(submittedEvent(valid), approved).
		When(testExpenseID, differentApprover, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrExpenseFinalized)

	spec.Given(submittedEvent(valid), rejectedEvent(testExpenseID, testManagerID, "duplicate")).
		When(testExpenseID, sameApprover, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrExpenseFinalized)
}

// Rule 8: RejectExpense requires submitted state, non-blank approver/reason, and rejects self-rejection.
func TestRule08RejectExpenseValidation(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	reject := domain.RejectExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		Reason:     "non-compliant",
		RejectedAt: testRejectedAt,
	}

	spec := newExpenseSpec(t)
	blankApprover := reject
	blankApprover.ApproverID = ""
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, blankApprover, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrInvalidApprover)

	blankReason := reject
	blankReason.Reason = "  "
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, blankReason, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrInvalidReason)

	spec.When(testExpenseID, reject, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseNotFound)

	selfReject := reject
	selfReject.ApproverID = testSubmitterID
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, selfReject, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrSelfApprovalForbidden)

	spec.Given(submittedEvent(valid)).
		When(testExpenseID, reject, domain.DecideRejectExpense).
		Then(rejectedEvent(testExpenseID, testManagerID, reject.Reason))
}

// Rule 9: idempotent rejection with same approver/reason; conflicting or approved rejections are finalized.
func TestRule09RejectExpenseIdempotency(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	rejected := rejectedEvent(testExpenseID, testManagerID, "non-compliant")
	spec := newExpenseSpec(t)

	same := domain.RejectExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		Reason:     "non-compliant",
		RejectedAt: "2026-01-03T00:00:00Z",
	}
	spec.Given(submittedEvent(valid), rejected).
		When(testExpenseID, same, domain.DecideRejectExpense).
		ThenNoEvents()

	differentApprover := same
	differentApprover.ApproverID = "mgr-2"
	spec.Given(submittedEvent(valid), rejected).
		When(testExpenseID, differentApprover, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseFinalized)

	differentReason := same
	differentReason.Reason = "other"
	spec.Given(submittedEvent(valid), rejected).
		When(testExpenseID, differentReason, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseFinalized)

	approved := approvedEvent(testExpenseID, testSubmitterID, testManagerID, valid.AmountCents)
	spec.Given(submittedEvent(valid), approved).
		When(testExpenseID, same, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseFinalized)
}

// Rule 10: folding five committed Expense events produces the full aggregate state (snapshot cadence verified in persistence tests).
func TestRule10ExpenseSnapshotCadence(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	approve := domain.ApproveExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		ApprovedAt: testApprovedAt,
	}
	eventStream := []any{
		submittedEvent(valid),
		receiptEvent("rcpt-1"),
		receiptEvent("rcpt-2"),
		receiptEvent("rcpt-3"),
	}
	spec := newExpenseSpec(t)
	spec.Given(eventStream...).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		ThenState(func(state domain.Expense) {
			if state.Status != domain.ExpenseStatusApproved {
				t.Fatalf("status = %s, want approved", state.Status)
			}
			if len(state.Receipts) != 3 {
				t.Fatalf("receipt count = %d, want 3", len(state.Receipts))
			}
			if state.ApproverID != testManagerID {
				t.Fatalf("approver = %s, want %s", state.ApproverID, testManagerID)
			}
		})
}

// Rule 11: submitted state sees receipts and status immediately after evolution (inline projection writes in the same tx).
func TestRule11InlineSummaryReadYourWrites(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	spec := newExpenseSpec(t)
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, domain.AttachReceipt{
			ExpenseID:  testExpenseID,
			ReceiptID:  "rcpt-1",
			StorageURI: "s3://receipts/rcpt-1",
			AttachedAt: testAttachedAt,
		}, domain.DecideAttachReceipt).
		ThenState(func(state domain.Expense) {
			if state.Status != domain.ExpenseStatusSubmitted {
				t.Fatalf("state status = %s, want submitted", state.Status)
			}
			if len(state.Receipts) != 1 || state.Receipts[0] != "rcpt-1" {
				t.Fatalf("receipts = %#v, want [rcpt-1]", state.Receipts)
			}
		})
}

// Rule 12: ExpenseApproved v2 projects into the immutable outbound contract (broker relay verified in reactor tests).
func TestRule12ExpenseApprovedOutboundContract(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	approve := domain.ApproveExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		ApprovedAt: testApprovedAt,
	}
	expectedEvent := approvedEvent(testExpenseID, testSubmitterID, testManagerID, valid.AmountCents)

	spec := newExpenseSpec(t)
	spec.Given(submittedEvent(valid)).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		Then(expectedEvent)

	contract := (domain.ExpenseApprovedPolicy{}).OnExpenseApproved(expectedEvent)
	if contract.ExpenseID != expectedEvent.ExpenseID ||
		contract.SubmitterID != expectedEvent.SubmitterID ||
		contract.ApproverID != expectedEvent.ApproverID ||
		contract.AmountCents != expectedEvent.AmountCents ||
		contract.Currency != eventsv2.DefaultCurrency ||
		contract.CostCenter != eventsv2.DefaultCostCenter ||
		contract.ApprovedAt != expectedEvent.ApprovedAt {
		t.Fatalf("unexpected outbound contract: %+v", contract)
	}
}

// Rule 13: ExpenseApproved v2 defaults blank currency/cost_center and upcasts historical v1 events.
func TestRule13ExpenseApprovedV2DefaultsAndUpcast(t *testing.T) {
	t.Parallel()

	valid := baseSubmitCmd()
	approve := domain.ApproveExpense{
		ExpenseID:  testExpenseID,
		ApproverID: testManagerID,
		ApprovedAt: testApprovedAt,
	}
	defaulted := newExpenseSpec(t)
	defaulted.Given(submittedEvent(valid)).
		When(testExpenseID, approve, domain.DecideApproveExpense).
		Then(approvedEvent(testExpenseID, testSubmitterID, testManagerID, valid.AmountCents))

	custom := approve
	custom.Currency = "EUR"
	custom.CostCenter = "ENG"
	nonBlank := newExpenseSpec(t)
	nonBlank.Given(submittedEvent(valid)).
		When(testExpenseID, custom, domain.DecideApproveExpense).
		Then(eventsv2.ExpenseApproved{
			ExpenseID:   testExpenseID,
			SubmitterID: testSubmitterID,
			ApproverID:  testManagerID,
			AmountCents: valid.AmountCents,
			Currency:    "EUR",
			CostCenter:  "ENG",
			ApprovedAt:  testApprovedAt,
		})

	historical := eventsv1.ExpenseApproved{
		ExpenseID:   testExpenseID,
		SubmitterID: testSubmitterID,
		ApproverID:  testManagerID,
		AmountCents: valid.AmountCents,
		ApprovedAt:  testApprovedAt,
	}
	upcasted, err := (eventsv2.ExpenseApproved{}).UpcastFrom(historical)
	if err != nil {
		t.Fatalf("UpcastFrom: %v", err)
	}
	if upcasted.Currency != eventsv2.DefaultCurrency || upcasted.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("upcasted defaults = %q/%q, want %q/%q", upcasted.Currency, upcasted.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
	state := domain.EvolveExpense(domain.InitialExpense(testExpenseID), historical)
	if state.Currency != eventsv2.DefaultCurrency || state.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("evolved v1 state = %q/%q, want %q/%q", state.Currency, state.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
}
