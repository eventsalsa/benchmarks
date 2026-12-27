package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

const (
	testTransferID     = "11111111-1111-4111-8111-111111111111"
	testSrcAcctID      = "22222222-2222-4222-8222-222222222222"
	testDstAcctID      = "33333333-3333-4333-8333-333333333333"
	testEntryID        = "44444444-4444-4444-8444-444444444444"
	testReversalEntry  = "55555555-5555-4555-8555-555555555555"
	testOtherEntryID   = "66666666-6666-4666-8666-666666666666"
	testThresholdMinor = int64(1_000_000)
)

func baseTime() time.Time {
	return time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
}

func decideInitiateDefault(state domain.Transfer, cmd domain.InitiateTransfer) ([]any, error) {
	return domain.DecideInitiateTransfer(state, cmd, testThresholdMinor)
}

func initiatedV1Event() eventsv1.TransferInitiated {
	return eventsv1.TransferInitiated{
		TransferID:               testTransferID,
		SourceAccountID:          testSrcAcctID,
		DestinationAccountID:     testDstAcctID,
		DestinationAccountNumber: "998877665544",
		DestinationRoutingNumber: "021000021",
		DestinationAccountLast4:  "5544",
		AmountMinor:              25000,
		Currency:                 "USD",
		IdempotencyKey:           "idem-001",
		InitiatedBy:              "op-alice",
		InitiatedAt:              baseTime(),
	}
}

func initiatedV2Event(amount int64, requiresApproval bool) eventsv2.TransferInitiated {
	return eventsv2.TransferInitiated{
		TransferID:               testTransferID,
		SourceAccountID:          testSrcAcctID,
		DestinationAccountID:     testDstAcctID,
		DestinationAccountNumber: "998877665544",
		DestinationRoutingNumber: "021000021",
		DestinationAccountLast4:  "5544",
		AmountMinor:              amount,
		Currency:                 "USD",
		IdempotencyKey:           "idem-001",
		InitiatedBy:              "op-alice",
		RequiresApproval:         requiresApproval,
		InitiatedAt:              baseTime(),
	}
}

func settledEvent() eventsv1.TransferSettled {
	return eventsv1.TransferSettled{
		TransferID:           testTransferID,
		SourceAccountID:      testSrcAcctID,
		DestinationAccountID: testDstAcctID,
		AmountMinor:          25000,
		Currency:             "USD",
		ProviderRef:          "prov-ref-1",
		SettledAt:            baseTime().Add(time.Minute),
	}
}

func confirmedEvent() eventsv1.TransferPostingConfirmed {
	return eventsv1.TransferPostingConfirmed{
		TransferID:     testTransferID,
		JournalEntryID: testEntryID,
		AmountMinor:    25000,
		Currency:       "USD",
		ConfirmedAt:    baseTime().Add(2 * time.Minute),
	}
}

func reversedEvent(reason string) eventsv1.TransferReversed {
	return eventsv1.TransferReversed{
		TransferID:             testTransferID,
		OriginalJournalEntryID: testEntryID,
		SourceAccountID:        testSrcAcctID,
		DestinationAccountID:   testDstAcctID,
		AmountMinor:            25000,
		Currency:               "USD",
		ReversedBy:             "approver-bob",
		Reason:                 reason,
		ReversedAt:             baseTime().Add(3 * time.Minute),
	}
}

func TestInitiateTransferAndThresholdRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)

	// Rules 1, 2, 4: below threshold sets pending_settlement and requires_approval=false.
	spec.Given().
		When(testTransferID, domain.InitiateTransfer{
			TransferID:               testTransferID,
			SourceAccountID:          testSrcAcctID,
			DestinationAccountID:     testDstAcctID,
			DestinationAccountNumber: "998877665544",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              25000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-001",
			InitiatedBy:              "op-alice",
			InitiatedAt:              baseTime(),
		}, decideInitiateDefault).
		Then(initiatedV2Event(25000, false)).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusPendingSettlement || s.RequiresApproval || s.DestinationAccountLast4 != "5544" {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	// Rule 1 boundary: amount == threshold -> requires_approval=false, pending_settlement.
	spec.Given().
		When(testTransferID, domain.InitiateTransfer{
			TransferID:               testTransferID,
			SourceAccountID:          testSrcAcctID,
			DestinationAccountID:     testDstAcctID,
			DestinationAccountNumber: "998877665544",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              testThresholdMinor,
			Currency:                 "USD",
			IdempotencyKey:           "idem-001",
			InitiatedBy:              "op-alice",
			InitiatedAt:              baseTime(),
		}, decideInitiateDefault).
		Then(initiatedV2Event(testThresholdMinor, false)).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusPendingSettlement || s.RequiresApproval {
				t.Fatalf("exact threshold should not require approval: %+v", s)
			}
		})

	// Rule 1 boundary: amount == threshold + 1 -> requires_approval=true, pending_approval.
	spec.Given().
		When(testTransferID, domain.InitiateTransfer{
			TransferID:               testTransferID,
			SourceAccountID:          testSrcAcctID,
			DestinationAccountID:     testDstAcctID,
			DestinationAccountNumber: "998877665544",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              testThresholdMinor + 1,
			Currency:                 "USD",
			IdempotencyKey:           "idem-001",
			InitiatedBy:              "op-alice",
			InitiatedAt:              baseTime(),
		}, decideInitiateDefault).
		Then(initiatedV2Event(testThresholdMinor+1, true)).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusPendingApproval || !s.RequiresApproval {
				t.Fatalf("above threshold must require approval: %+v", s)
			}
		})

	// Rule 1 boundary: threshold == 0 means every positive amount requires approval.
	spec.Given().
		When(testTransferID, domain.InitiateTransfer{
			TransferID:               testTransferID,
			SourceAccountID:          testSrcAcctID,
			DestinationAccountID:     testDstAcctID,
			DestinationAccountNumber: "998877665544",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              1,
			Currency:                 "USD",
			IdempotencyKey:           "idem-001",
			InitiatedBy:              "op-alice",
			InitiatedAt:              baseTime(),
		}, func(s domain.Transfer, c domain.InitiateTransfer) ([]any, error) {
			return domain.DecideInitiateTransfer(s, c, 0)
		}).
		Then(initiatedV2Event(1, true))

	// Rule 5: v1 -> v2 upcast preserves fields and defaults requires_approval=false.
	upcasted := eventsv2.UpcastTransferInitiatedV1ToV2(initiatedV1Event())
	if upcasted.RequiresApproval || upcasted.AmountMinor != 25000 || upcasted.DestinationAccountNumber != "998877665544" {
		t.Fatalf("unexpected upcast result: %+v", upcasted)
	}
	replayed := domain.EvolveTransfer(domain.InitialTransfer(testTransferID), initiatedV1Event())
	if replayed.Status != domain.StatusPendingSettlement || replayed.RequiresApproval {
		t.Fatalf("v1 replay should evolve to pending_settlement: %+v", replayed)
	}

	// Rule 2: invalid requests rejected.
	invalidCases := []struct {
		name string
		cmd  domain.InitiateTransfer
	}{
		{"zero amount", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: 0, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"negative amount", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: -5, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"bad currency", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: 100, Currency: "usd", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"same accounts", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testSrcAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: 100, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"nil uuid", domain.InitiateTransfer{TransferID: "00000000-0000-0000-0000-000000000000", SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: 100, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"missing account number", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: " ", DestinationRoutingNumber: "021000021", AmountMinor: 100, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"missing routing number", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "", AmountMinor: 100, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"missing idempotency key", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: 100, Currency: "USD", IdempotencyKey: "", InitiatedBy: "op", InitiatedAt: baseTime()}},
		{"missing actor", domain.InitiateTransfer{TransferID: testTransferID, SourceAccountID: testSrcAcctID, DestinationAccountID: testDstAcctID, DestinationAccountNumber: "123456", DestinationRoutingNumber: "021000021", AmountMinor: 100, Currency: "USD", IdempotencyKey: "k", InitiatedBy: "", InitiatedAt: baseTime()}},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
				Given().
				When(testTransferID, tc.cmd, decideInitiateDefault).
				ThenErrorIs(domain.ErrInvalidTransferRequest)
		})
	}

	// Rule 3: duplicate idempotency key rejected.
	spec.Given(initiatedV2Event(25000, false)).
		When(testTransferID, domain.InitiateTransfer{
			TransferID:               testTransferID,
			SourceAccountID:          testSrcAcctID,
			DestinationAccountID:     testDstAcctID,
			DestinationAccountNumber: "998877665544",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              25000,
			Currency:                 "USD",
			IdempotencyKey:           "idem-001",
			InitiatedBy:              "op-alice",
			InitiatedAt:              baseTime(),
		}, decideInitiateDefault).
		ThenErrorIs(domain.ErrDuplicateIdempotencyKey)
}

func TestApprovalAndRejectionRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)
	t1 := baseTime().Add(time.Minute)
	highValue := initiatedV2Event(testThresholdMinor+1, true)

	// Rule 6: approve transitions pending_approval -> pending_settlement.
	spec.Given(highValue).
		When(testTransferID, domain.ApproveTransfer{
			TransferID: testTransferID, ApprovedBy: "approver-bob", Reason: "verified invoice", ApprovedAt: t1,
		}, domain.DecideApproveTransfer).
		Then(eventsv1.TransferApproved{
			TransferID: testTransferID, ApprovedBy: "approver-bob", Reason: "verified invoice", ApprovedAt: t1,
		}).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusPendingSettlement || s.ApprovedBy != "approver-bob" || s.ApprovalReason != "verified invoice" {
				t.Fatalf("unexpected approved state: %+v", s)
			}
		})

	// Rule 6: self-approval forbidden.
	spec.Given(highValue).
		When(testTransferID, domain.ApproveTransfer{
			TransferID: testTransferID, ApprovedBy: "op-alice", Reason: "self", ApprovedAt: t1,
		}, domain.DecideApproveTransfer).
		ThenErrorIs(domain.ErrSelfApprovalForbidden)

	// Rule 6: approve not found & not pending_approval.
	spec.Given().
		When(testTransferID, domain.ApproveTransfer{
			TransferID: testTransferID, ApprovedBy: "approver-bob", ApprovedAt: t1,
		}, domain.DecideApproveTransfer).
		ThenErrorIs(domain.ErrTransferNotFound)

	spec.Given(initiatedV2Event(25000, false)).
		When(testTransferID, domain.ApproveTransfer{
			TransferID: testTransferID, ApprovedBy: "approver-bob", ApprovedAt: t1,
		}, domain.DecideApproveTransfer).
		ThenErrorIs(domain.ErrTransferNotPendingApproval)

	// Rule 7: reject transitions pending_approval -> rejected (terminal).
	rejectedEv := eventsv1.TransferRejected{
		TransferID: testTransferID, RejectedBy: "approver-bob", Reason: "limit exceeded", RejectedAt: t1,
	}
	spec.Given(highValue).
		When(testTransferID, domain.RejectTransfer{
			TransferID: testTransferID, RejectedBy: "approver-bob", Reason: "limit exceeded", RejectedAt: t1,
		}, domain.DecideRejectTransfer).
		Then(rejectedEv).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusRejected || s.RejectedBy != "approver-bob" || s.RejectionReason != "limit exceeded" {
				t.Fatalf("unexpected rejected state: %+v", s)
			}
		})

	// Rule 7: self-rejection forbidden.
	spec.Given(highValue).
		When(testTransferID, domain.RejectTransfer{
			TransferID: testTransferID, RejectedBy: "op-alice", Reason: "self", RejectedAt: t1,
		}, domain.DecideRejectTransfer).
		ThenErrorIs(domain.ErrSelfApprovalForbidden)

	// Rule 7: settlement callback on pending_approval and rejected -> conflict.
	spec.Given(highValue).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: testThresholdMinor + 1, Currency: "USD", ProviderRef: "prov-x", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)

	spec.Given(highValue, rejectedEv).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: testThresholdMinor + 1, Currency: "USD", ProviderRef: "prov-x", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)

	// Rule 12: cancel allowed on pending_approval, rejected on rejected.
	spec.Given(highValue).
		When(testTransferID, domain.CancelTransfer{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "withdrawn", CancelledAt: t1,
		}, domain.DecideCancelTransfer).
		Then(eventsv1.TransferCancelled{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "withdrawn", CancelledAt: t1,
		})

	spec.Given(highValue, rejectedEv).
		When(testTransferID, domain.CancelTransfer{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "late", CancelledAt: t1,
		}, domain.DecideCancelTransfer).
		ThenErrorIs(domain.ErrTransferAlreadyFinalized)

	// PaymentSubmissionPolicy returns nil when requires_approval=true.
	if req := domain.PlanPaymentSubmission(highValue); req != nil {
		t.Fatalf("expected nil submission plan for pending_approval transfer, got %+v", req)
	}
	if req := domain.PlanPaymentSubmission(initiatedV2Event(25000, false)); req == nil || req.TransferID != testTransferID {
		t.Fatalf("expected submission plan for low-value transfer, got %+v", req)
	}
}

func TestSettlementCallbackRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)
	t1 := baseTime().Add(time.Minute)

	// Missing transfer -> not found.
	spec.Given().
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrTransferNotFound)

	// Rule 9: settled outcome.
	spec.Given(initiatedV2Event(25000, false)).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		Then(settledEvent())

	// Rule 9: amount & currency mismatch.
	spec.Given(initiatedV2Event(25000, false)).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 24999, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementMismatch)

	spec.Given(initiatedV2Event(25000, false)).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "EUR", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementMismatch)

	// Rule 10: duplicate settled callback -> noop.
	spec.Given(initiatedV2Event(25000, false), settledEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1.Add(time.Second),
		}, domain.DecideRecordSettlementCallback).
		ThenNoEvents()

	// Rule 11: settled after reversal_pending or reversed -> conflict.
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), reversedEvent("dup charge")).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)

	revConfirmed := eventsv1.TransferReversalConfirmed{
		TransferID: testTransferID, ReversalJournalEntryID: testReversalEntry,
		AmountMinor: 25000, Currency: "USD", ConfirmedAt: baseTime().Add(4 * time.Minute),
	}
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), reversedEvent("dup charge"), revConfirmed).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)
}

func TestReversalConfirmEraseAndPolicies(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)
	t2 := baseTime().Add(2 * time.Minute)
	t3 := baseTime().Add(3 * time.Minute)
	t4 := baseTime().Add(4 * time.Minute)

	// Rule 17: ReverseTransfer requires non-empty reason and completed state.
	spec.Given().
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "err", ReversedAt: t3,
		}, domain.DecideReverseTransfer).
		ThenErrorIs(domain.ErrTransferNotFound)

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent()).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "   ", ReversedAt: t3,
		}, domain.DecideReverseTransfer).
		ThenErrorIs(domain.ErrInvalidReversalRequest)

	spec.Given(initiatedV2Event(25000, false)).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "premature", ReversedAt: t3,
		}, domain.DecideReverseTransfer).
		ThenErrorIs(domain.ErrTransferNotReversible)

	spec.Given(initiatedV2Event(25000, false), settledEvent()).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "unposted", ReversedAt: t3,
		}, domain.DecideReverseTransfer).
		ThenErrorIs(domain.ErrTransferNotReversible)

	// Rule 17: valid reversal emits TransferReversed referencing original_journal_entry_id.
	revEv := reversedEvent("duplicate charge")
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent()).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "duplicate charge", ReversedAt: t3,
		}, domain.DecideReverseTransfer).
		Then(revEv).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusReversalPending || s.ReversalReason != "duplicate charge" {
				t.Fatalf("unexpected reversal_pending state: %+v", s)
			}
		})

	// Rule 18: duplicate ReverseTransfer same reason -> noop; different reason -> conflict.
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "duplicate charge", ReversedAt: t4,
		}, domain.DecideReverseTransfer).
		ThenNoEvents()

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "different reason", ReversedAt: t4,
		}, domain.DecideReverseTransfer).
		ThenErrorIs(domain.ErrReversalStateConflict)

	// Rule 20: ConfirmTransferReversal transitions reversal_pending -> reversed.
	revConfirmEv := eventsv1.TransferReversalConfirmed{
		TransferID: testTransferID, ReversalJournalEntryID: testReversalEntry,
		AmountMinor: 25000, Currency: "USD", ConfirmedAt: t4,
	}
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent()).
		When(testTransferID, domain.ConfirmTransferReversal{
			TransferID: testTransferID, ReversalJournalEntryID: testReversalEntry,
			AmountMinor: 25000, Currency: "USD", ConfirmedAt: t4,
		}, domain.DecideConfirmTransferReversal).
		ThenErrorIs(domain.ErrTransferNotPendingReversal)

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv).
		When(testTransferID, domain.ConfirmTransferReversal{
			TransferID: testTransferID, ReversalJournalEntryID: testReversalEntry,
			AmountMinor: 999, Currency: "USD", ConfirmedAt: t4,
		}, domain.DecideConfirmTransferReversal).
		ThenErrorIs(domain.ErrPostingMismatch)

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv).
		When(testTransferID, domain.ConfirmTransferReversal{
			TransferID: testTransferID, ReversalJournalEntryID: testReversalEntry,
			AmountMinor: 25000, Currency: "USD", ConfirmedAt: t4,
		}, domain.DecideConfirmTransferReversal).
		Then(revConfirmEv).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusReversed || s.ReversalJournalEntryID != testReversalEntry {
				t.Fatalf("unexpected reversed state: %+v", s)
			}
		})

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv, revConfirmEv).
		When(testTransferID, domain.ConfirmTransferReversal{
			TransferID: testTransferID, ReversalJournalEntryID: testReversalEntry,
			AmountMinor: 25000, Currency: "USD", ConfirmedAt: t4.Add(time.Second),
		}, domain.DecideConfirmTransferReversal).
		ThenNoEvents()

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv, revConfirmEv).
		When(testTransferID, domain.ConfirmTransferReversal{
			TransferID: testTransferID, ReversalJournalEntryID: testOtherEntryID,
			AmountMinor: 25000, Currency: "USD", ConfirmedAt: t4.Add(time.Second),
		}, domain.DecideConfirmTransferReversal).
		ThenErrorIs(domain.ErrPostingMismatch)

	// Rule 15: duplicate ConfirmLedgerPosting after reversal returns noop.
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv, revConfirmEv).
		When(testTransferID, domain.ConfirmLedgerPosting{
			TransferID: testTransferID, JournalEntryID: testEntryID,
			AmountMinor: 25000, Currency: "USD", ConfirmedAt: t2,
		}, domain.DecideConfirmLedgerPosting).
		ThenNoEvents()

	// Rule 18: ReverseTransfer after reversed with same reason -> noop; different reason -> conflict.
	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv, revConfirmEv).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "duplicate charge", ReversedAt: t4,
		}, domain.DecideReverseTransfer).
		ThenNoEvents()

	spec.Given(initiatedV2Event(25000, false), settledEvent(), confirmedEvent(), revEv, revConfirmEv).
		When(testTransferID, domain.ReverseTransfer{
			TransferID: testTransferID, ReversedBy: "approver-bob", Reason: "other", ReversedAt: t4,
		}, domain.DecideReverseTransfer).
		ThenErrorIs(domain.ErrReversalStateConflict)

	// Rule 19: PlanReversalConfirmation ignores non-reversal and unlinked v2 events.
	if got := domain.PlanReversalConfirmation(domain.JournalEntryPostedV2Notice{
		EntryID: testReversalEntry, SourceTransferID: testTransferID, EntryType: "settlement",
		Currency: "USD", TotalMinor: 25000, PostedAt: t4,
	}); got != nil {
		t.Fatalf("expected nil for settlement v2 notice, got %+v", got)
	}
	if got := domain.PlanReversalConfirmation(domain.JournalEntryPostedV2Notice{
		EntryID: testReversalEntry, EntryType: "reversal",
		Currency: "USD", TotalMinor: 25000, PostedAt: t4,
	}); got != nil {
		t.Fatalf("expected nil for unlinked reversal notice, got %+v", got)
	}
	if got := domain.PlanReversalConfirmation(domain.JournalEntryPostedV2Notice{
		EntryID: testReversalEntry, SourceTransferID: testTransferID, EntryType: "reversal",
		ReversesEntryID: testEntryID, Currency: "USD", TotalMinor: 25000, PostedAt: t4,
	}); got == nil || got.ReversalJournalEntryID != testReversalEntry {
		t.Fatalf("expected reversal confirmation intent, got %+v", got)
	}

	// Rule 22: EraseBankDetails idempotent even after v1 upcast.
	eraseEv := eventsv1.TransferBankDetailsErased{
		TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2,
	}
	spec.Given(initiatedV1Event()).
		When(testTransferID, domain.EraseBankDetails{
			TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2,
		}, domain.DecideEraseBankDetails).
		Then(eraseEv).
		ThenState(func(s domain.Transfer) {
			if !s.BankDetailsErased || s.DestinationAccountNumber != "" || s.DestinationRoutingNumber != "" || s.DestinationAccountLast4 != "5544" {
				t.Fatalf("unexpected erased state: %+v", s)
			}
		})
	spec.Given(initiatedV1Event(), eraseEv).
		When(testTransferID, domain.EraseBankDetails{
			TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2.Add(time.Second),
		}, domain.DecideEraseBankDetails).
		ThenNoEvents()
}
