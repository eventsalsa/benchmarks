package domain_test

import (
	"testing"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
	eventspb "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/events"
)

func expenseSpec(t *testing.T) *spectest.Spec[domain.Expense, domain.Event] {
	t.Helper()
	return spectest.For(t, domain.Initial, domain.Evolve)
}

func validExpenseCommand() domain.SubmitExpense {
	return domain.SubmitExpense{
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		Title:       "Client lunch",
		AmountCents: 12500,
		Currency:    "USD",
	}
}

func submittedEvent() eventsv1.ExpenseSubmitted {
	cmd := validExpenseCommand()
	return eventsv1.ExpenseSubmitted{
		ExpenseID:   cmd.ExpenseID,
		SubmitterID: cmd.SubmitterID,
		Title:       cmd.Title,
		AmountCents: cmd.AmountCents,
		Currency:    cmd.Currency,
	}
}

// Rule 1: SubmitExpense validates required fields, positive amount, and 3-letter uppercase currency.
func TestExpenseRule01_SubmitValidation(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)

	invalid := []domain.SubmitExpense{
		{SubmitterID: "emp-1", Title: "t", AmountCents: 1, Currency: "USD"},
		{ExpenseID: "e", SubmitterID: "", Title: "t", AmountCents: 1, Currency: "USD"},
		{ExpenseID: "e", SubmitterID: "emp-1", Title: "", AmountCents: 1, Currency: "USD"},
		{ExpenseID: "e", SubmitterID: "emp-1", Title: "t", AmountCents: 0, Currency: "USD"},
		{ExpenseID: "e", SubmitterID: "emp-1", Title: "t", AmountCents: -5, Currency: "USD"},
		{ExpenseID: "e", SubmitterID: "emp-1", Title: "t", AmountCents: 1, Currency: "usd"},
		{ExpenseID: "e", SubmitterID: "emp-1", Title: "t", AmountCents: 1, Currency: "US"},
		{ExpenseID: "e", SubmitterID: "emp-1", Title: "t", AmountCents: 1, Currency: "US1"},
	}
	for _, cmd := range invalid {
		spec.When("exp-1", cmd, domain.DecideSubmitExpense).ThenErrorIs(domain.ErrInvalidExpense)
	}

	spec.When("exp-1", validExpenseCommand(), domain.DecideSubmitExpense).
		Then(submittedEvent()).
		ThenState(func(state domain.Expense) {
			if state.Status != domain.StatusSubmitted || state.AmountCents != 12500 || state.Currency != "USD" {
				t.Fatalf("unexpected state: %+v", state)
			}
		})
}

// Rule 2: identical replay is a no-op; conflicting replay is rejected as already existing.
func TestExpenseRule02_SubmitIdempotencyAndConflict(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)
	cmd := validExpenseCommand()

	spec.Given(submittedEvent()).
		When("exp-1", cmd, domain.DecideSubmitExpense).
		ThenNoEvents()

	conflicts := []domain.SubmitExpense{
		func() domain.SubmitExpense { c := cmd; c.SubmitterID = "emp-2"; return c }(),
		func() domain.SubmitExpense { c := cmd; c.Title = "Other"; return c }(),
		func() domain.SubmitExpense { c := cmd; c.AmountCents = 1; return c }(),
		func() domain.SubmitExpense { c := cmd; c.Currency = "EUR"; return c }(),
	}
	for _, conflicting := range conflicts {
		spec.Given(submittedEvent()).
			When("exp-1", conflicting, domain.DecideSubmitExpense).
			ThenErrorIs(domain.ErrExpenseAlreadyExists)
	}
}

// Rule 3: AttachReceipt requires an existing SUBMITTED expense and non-empty receipt fields.
func TestExpenseRule03_AttachReceiptValidation(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)
	cmd := domain.AttachReceipt{ExpenseID: "exp-1", ReceiptID: "rcpt-1", StorageKey: "s3://r/1"}

	spec.When("exp-1", cmd, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrExpenseNotFound)

	spec.Given(submittedEvent()).When("exp-1", domain.AttachReceipt{ExpenseID: "exp-1", ReceiptID: "", StorageKey: "k"}, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrInvalidReceipt)
	spec.Given(submittedEvent()).When("exp-1", domain.AttachReceipt{ExpenseID: "exp-1", ReceiptID: "r", StorageKey: ""}, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrInvalidReceipt)

	spec.Given(submittedEvent()).When("exp-1", cmd, domain.DecideAttachReceipt).
		Then(eventsv1.ReceiptAttached{ExpenseID: "exp-1", ReceiptID: "rcpt-1", StorageKey: "s3://r/1"})

	approved := append([]domain.Event{submittedEvent()}, eventsv2.ExpenseApproved{
		ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "USD", CostCenter: "GENERAL",
	})
	spec.Given(approved...).When("exp-1", cmd, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)

	rejected := append([]domain.Event{submittedEvent()}, eventsv1.ExpenseRejected{
		ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "missing receipt",
	})
	spec.Given(rejected...).When("exp-1", cmd, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)
}

// Rule 4: duplicate receipt with same storage key is a no-op; differing key is invalid.
func TestExpenseRule04_AttachReceiptIdempotency(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)
	given := []domain.Event{
		submittedEvent(),
		eventsv1.ReceiptAttached{ExpenseID: "exp-1", ReceiptID: "rcpt-1", StorageKey: "s3://r/1"},
	}

	spec.Given(given...).
		When("exp-1", domain.AttachReceipt{ExpenseID: "exp-1", ReceiptID: "rcpt-1", StorageKey: "s3://r/1"}, domain.DecideAttachReceipt).
		ThenNoEvents()

	spec.Given(given...).
		When("exp-1", domain.AttachReceipt{ExpenseID: "exp-1", ReceiptID: "rcpt-1", StorageKey: "s3://r/2"}, domain.DecideAttachReceipt).
		ThenErrorIs(domain.ErrInvalidReceipt)
}

// Rule 5: Expense snapshots every 5 committed events.
func TestExpenseRule05_SnapshotEveryFive(t *testing.T) {
	t.Parallel()
	if domain.SnapshotEvery != 5 {
		t.Fatalf("domain.SnapshotEvery = %d, want 5", domain.SnapshotEvery)
	}
}

// Rule 6: ApproveExpense validates existing expense/approver/self-approval and defaults blank cost_center to GENERAL.
func TestExpenseRule06_ApproveValidationAndCostCenterDefault(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)

	spec.When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "mgr-1"}, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrExpenseNotFound)

	spec.Given(submittedEvent()).When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: ""}, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrInvalidApprover)

	spec.Given(submittedEvent()).When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "emp-1"}, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrSelfApprovalForbidden)

	spec.Given(submittedEvent()).When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "mgr-1"}, domain.DecideApproveExpense).
		Then(eventsv2.ExpenseApproved{
			ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "USD", CostCenter: "GENERAL",
		}).
		ThenState(func(state domain.Expense) {
			if state.CostCenter != "GENERAL" || state.Status != domain.StatusApproved {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(submittedEvent()).When("exp-1", domain.ApproveExpense{
		ExpenseID: "exp-1", ApproverID: "mgr-1", CostCenter: "  ENG-42  ",
	}, domain.DecideApproveExpense).
		Then(eventsv2.ExpenseApproved{
			ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "USD", CostCenter: "ENG-42",
		})
}

// Rule 7: same-approver replay is a no-op; other decisions conflict as already decided.
func TestExpenseRule07_ApproveIdempotencyAndConflict(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)
	approved := eventsv2.ExpenseApproved{
		ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "USD", CostCenter: "GENERAL",
	}
	rejected := eventsv1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "no"}

	spec.Given(submittedEvent(), approved).
		When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "mgr-1"}, domain.DecideApproveExpense).
		ThenNoEvents()

	spec.Given(submittedEvent(), approved).
		When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "mgr-2"}, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)

	spec.Given(submittedEvent(), rejected).
		When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "mgr-2"}, domain.DecideApproveExpense).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)
}

// Rule 8: ExpenseApproved v2 upcasts historical v1 events with deterministic currency and cost-center defaults.
func TestExpenseRule08_ExpenseApprovedV2UpcastsV1(t *testing.T) {
	t.Parallel()
	legacy := eventsv1.ExpenseApproved{
		ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "",
	}
	upcasted := eventsv2.UpcastFrom(legacy)
	if upcasted.Currency != "USD" || upcasted.CostCenter != "GENERAL" {
		t.Fatalf("upcasted legacy event = %+v, want currency USD and cost_center GENERAL", upcasted)
	}
	withCurrency := eventsv2.UpcastFrom(eventsv1.ExpenseApproved{
		ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "EUR",
	})
	if withCurrency.Currency != "EUR" || withCurrency.CostCenter != "GENERAL" {
		t.Fatalf("upcasted non-blank currency event = %+v, want currency EUR and cost_center GENERAL", withCurrency)
	}

	spec := expenseSpec(t)
	spec.Given(submittedEvent(), legacy).
		When("exp-1", domain.ApproveExpense{ExpenseID: "exp-1", ApproverID: "mgr-1"}, domain.DecideApproveExpense).
		ThenNoEvents().
		ThenState(func(state domain.Expense) {
			if state.CostCenter != "GENERAL" || state.Currency != "USD" {
				t.Fatalf("unexpected state after v1 upcast: %+v", state)
			}
		})
}

// Rule 9: RejectExpense validates existence, approver, reason, and self-approval protection.
func TestExpenseRule09_RejectValidationAndSelfApproval(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)

	spec.When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "policy"},
		domain.DecideRejectExpense).ThenErrorIs(domain.ErrExpenseNotFound)

	spec.Given(submittedEvent()).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "", Reason: "policy"}, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrInvalidApprover)

	spec.Given(submittedEvent()).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "emp-1", Reason: "policy"}, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrSelfApprovalForbidden)

	spec.Given(submittedEvent()).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: ""}, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrMissingRejectionReason)

	spec.Given(submittedEvent()).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "policy"}, domain.DecideRejectExpense).
		Then(eventsv1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "policy"})
}

// Rule 10: same-approver/reason replay is a no-op; approved or differing rejection conflicts.
func TestExpenseRule10_RejectIdempotencyAndConflict(t *testing.T) {
	t.Parallel()
	spec := expenseSpec(t)
	rejected := eventsv1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "policy"}
	approved := eventsv2.ExpenseApproved{
		ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "USD", CostCenter: "GENERAL",
	}

	spec.Given(submittedEvent(), rejected).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "policy"}, domain.DecideRejectExpense).
		ThenNoEvents()

	spec.Given(submittedEvent(), rejected).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-2", Reason: "policy"}, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)

	spec.Given(submittedEvent(), rejected).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "other"}, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)

	spec.Given(submittedEvent(), approved).
		When("exp-1", domain.RejectExpense{ExpenseID: "exp-1", ApproverID: "mgr-1", Reason: "policy"}, domain.DecideRejectExpense).
		ThenErrorIs(domain.ErrExpenseAlreadyDecided)
}

// Rule 11: approved state carries cost_center for the inline expense_summaries projection.
func TestExpenseRule11_ApprovedStateCarriesCostCenter(t *testing.T) {
	t.Parallel()
	state := domain.Evolve(domain.Initial("exp-1"), eventsv2.ExpenseApproved{
		ExpenseID: "exp-1", SubmitterID: "emp-1", ApproverID: "mgr-1", AmountCents: 12500, Currency: "USD", CostCenter: "ENG-42",
	})
	if state.CostCenter != "ENG-42" || state.Status != domain.StatusApproved {
		t.Fatalf("unexpected approved state: %+v", state)
	}
}

// Rule 12: ExpenseApproved publishes the immutable v2 integration contract and retains v1 as deprecated tombstone.
func TestExpenseRule12_IntegrationContractV2(t *testing.T) {
	t.Parallel()
	if eventspb.TopicExpenseApprovedV2 != "expenses.integration.expense_approved.v2" ||
		eventspb.ContractExpenseApprovedV2 != "expenses.integration.expense_approved.v2" {
		t.Fatalf("unexpected v2 contract constants: topic=%q contract=%q",
			eventspb.TopicExpenseApprovedV2, eventspb.ContractExpenseApprovedV2)
	}
	if eventspb.TopicExpenseApprovedV1 != "expenses.integration.expense_approved.v1" ||
		eventspb.ContractExpenseApprovedV1 != "expenses.integration.expense_approved.v1" {
		t.Fatalf("unexpected v1 tombstone constants: topic=%q contract=%q",
			eventspb.TopicExpenseApprovedV1, eventspb.ContractExpenseApprovedV1)
	}
}
