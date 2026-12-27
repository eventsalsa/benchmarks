package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

const (
	testTransferID = "11111111-1111-4111-8111-111111111111"
	testSrcAcctID  = "22222222-2222-4222-8222-222222222222"
	testDstAcctID  = "33333333-3333-4333-8333-333333333333"
	testEntryID    = "44444444-4444-4444-8444-444444444444"
)

func baseTime() time.Time {
	return time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
}

func initiatedEvent() eventsv1.TransferInitiated {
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

func TestInitiateTransferRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)

	// Rules 1, 2, 4: valid initiation sets pending_settlement and computes last4.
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
		}, domain.DecideInitiateTransfer).
		Then(initiatedEvent()).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusPendingSettlement || s.DestinationAccountLast4 != "5544" {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	// Rule 4: short account number keeps masked/trailing value.
	spec.Given().
		When(testTransferID, domain.InitiateTransfer{
			TransferID:               testTransferID,
			SourceAccountID:          testSrcAcctID,
			DestinationAccountID:     testDstAcctID,
			DestinationAccountNumber: "123",
			DestinationRoutingNumber: "021000021",
			AmountMinor:              100,
			Currency:                 "EUR",
			IdempotencyKey:           "idem-short",
			InitiatedBy:              "op-alice",
			InitiatedAt:              baseTime(),
		}, domain.DecideInitiateTransfer).
		ThenState(func(s domain.Transfer) {
			if s.DestinationAccountLast4 != "123" {
				t.Fatalf("unexpected last4: %q", s.DestinationAccountLast4)
			}
		})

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
				When(testTransferID, tc.cmd, domain.DecideInitiateTransfer).
				ThenErrorIs(domain.ErrInvalidTransferRequest)
		})
	}

	// Rule 3: duplicate idempotency key rejected.
	spec.Given(initiatedEvent()).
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
		}, domain.DecideInitiateTransfer).
		ThenErrorIs(domain.ErrDuplicateIdempotencyKey)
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

	// Rule 7: settled outcome.
	spec.Given(initiatedEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		Then(settledEvent()).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusSettled {
				t.Fatalf("expected settled, got %q", s.Status)
			}
		})

	// Rule 7: failed outcome.
	spec.Given(initiatedEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeFailed,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-f", ReasonCode: "insufficient_funds", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		Then(eventsv1.TransferFailed{
			TransferID: testTransferID, ProviderRef: "prov-ref-f", ReasonCode: "insufficient_funds", FailedAt: t1,
		}).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusFailed {
				t.Fatalf("expected failed, got %q", s.Status)
			}
		})

	// Rule 7: amount mismatch & currency mismatch.
	spec.Given(initiatedEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 24999, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementMismatch)

	spec.Given(initiatedEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "EUR", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementMismatch)

	// Rule 8: duplicate settled callback -> noop.
	spec.Given(initiatedEvent(), settledEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1.Add(time.Second),
		}, domain.DecideRecordSettlementCallback).
		ThenNoEvents()

	// Rule 8: duplicate failed callback -> noop.
	failedEv := eventsv1.TransferFailed{
		TransferID: testTransferID, ProviderRef: "prov-ref-f", ReasonCode: "declined", FailedAt: t1,
	}
	spec.Given(initiatedEvent(), failedEv).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeFailed,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-f", ReasonCode: "declined", OccurredAt: t1.Add(time.Second),
		}, domain.DecideRecordSettlementCallback).
		ThenNoEvents()

	// Rule 9: conflicting callbacks.
	spec.Given(initiatedEvent(), settledEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeFailed,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", ReasonCode: "late_fail", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)

	spec.Given(initiatedEvent(), settledEvent()).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "different-ref", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)

	spec.Given(initiatedEvent(), failedEv).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-f", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)

	cancelledEv := eventsv1.TransferCancelled{
		TransferID: testTransferID, CancelledBy: "op-alice", Reason: "mistake", CancelledAt: t1,
	}
	spec.Given(initiatedEvent(), cancelledEv).
		When(testTransferID, domain.RecordSettlementCallback{
			TransferID: testTransferID, Outcome: domain.SettlementOutcomeSettled,
			AmountMinor: 25000, Currency: "USD", ProviderRef: "prov-ref-1", OccurredAt: t1,
		}, domain.DecideRecordSettlementCallback).
		ThenErrorIs(domain.ErrSettlementStateConflict)
}

func TestCancelConfirmEraseAndPolicies(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)
	t1 := baseTime().Add(time.Minute)
	t2 := baseTime().Add(2 * time.Minute)

	// Rule 10: cancel pending transfer succeeds; finalized rejects.
	spec.Given().
		When(testTransferID, domain.CancelTransfer{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "stop", CancelledAt: t1,
		}, domain.DecideCancelTransfer).
		ThenErrorIs(domain.ErrTransferNotFound)

	spec.Given(initiatedEvent()).
		When(testTransferID, domain.CancelTransfer{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "stop", CancelledAt: t1,
		}, domain.DecideCancelTransfer).
		Then(eventsv1.TransferCancelled{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "stop", CancelledAt: t1,
		}).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusCancelled {
				t.Fatalf("expected cancelled, got %q", s.Status)
			}
		})

	spec.Given(initiatedEvent(), settledEvent()).
		When(testTransferID, domain.CancelTransfer{
			TransferID: testTransferID, CancelledBy: "op-alice", Reason: "too late", CancelledAt: t2,
		}, domain.DecideCancelTransfer).
		ThenErrorIs(domain.ErrTransferAlreadyFinalized)

	// Rule 13: ConfirmLedgerPosting.
	spec.Given(initiatedEvent()).
		When(testTransferID, domain.ConfirmLedgerPosting{
			TransferID: testTransferID, JournalEntryID: testEntryID, AmountMinor: 25000, Currency: "USD", ConfirmedAt: t2,
		}, domain.DecideConfirmLedgerPosting).
		ThenErrorIs(domain.ErrTransferNotSettled)

	spec.Given(initiatedEvent(), settledEvent()).
		When(testTransferID, domain.ConfirmLedgerPosting{
			TransferID: testTransferID, JournalEntryID: testEntryID, AmountMinor: 20000, Currency: "USD", ConfirmedAt: t2,
		}, domain.DecideConfirmLedgerPosting).
		ThenErrorIs(domain.ErrPostingMismatch)

	confirmEv := eventsv1.TransferPostingConfirmed{
		TransferID: testTransferID, JournalEntryID: testEntryID, AmountMinor: 25000, Currency: "USD", ConfirmedAt: t2,
	}
	spec.Given(initiatedEvent(), settledEvent()).
		When(testTransferID, domain.ConfirmLedgerPosting{
			TransferID: testTransferID, JournalEntryID: testEntryID, AmountMinor: 25000, Currency: "USD", ConfirmedAt: t2,
		}, domain.DecideConfirmLedgerPosting).
		Then(confirmEv).
		ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusCompleted || s.JournalEntryID != testEntryID {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	spec.Given(initiatedEvent(), settledEvent(), confirmEv).
		When(testTransferID, domain.ConfirmLedgerPosting{
			TransferID: testTransferID, JournalEntryID: testEntryID, AmountMinor: 25000, Currency: "USD", ConfirmedAt: t2.Add(time.Second),
		}, domain.DecideConfirmLedgerPosting).
		ThenNoEvents()

	spec.Given(initiatedEvent(), settledEvent(), confirmEv).
		When(testTransferID, domain.ConfirmLedgerPosting{
			TransferID: testTransferID, JournalEntryID: "55555555-5555-4555-8555-555555555555", AmountMinor: 25000, Currency: "USD", ConfirmedAt: t2,
		}, domain.DecideConfirmLedgerPosting).
		ThenErrorIs(domain.ErrPostingMismatch)

	// Rule 15: EraseBankDetails clears state and repeats as noop.
	eraseEv := eventsv1.TransferBankDetailsErased{
		TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2,
	}
	spec.Given().
		When(testTransferID, domain.EraseBankDetails{
			TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2,
		}, domain.DecideEraseBankDetails).
		ThenErrorIs(domain.ErrTransferNotFound)

	spec.Given(initiatedEvent()).
		When(testTransferID, domain.EraseBankDetails{
			TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2,
		}, domain.DecideEraseBankDetails).
		Then(eraseEv).
		ThenState(func(s domain.Transfer) {
			if !s.BankDetailsErased || s.DestinationAccountNumber != "" || s.DestinationRoutingNumber != "" || s.DestinationAccountLast4 != "5544" {
				t.Fatalf("unexpected erased state: %+v", s)
			}
		})

	spec.Given(initiatedEvent(), eraseEv).
		When(testTransferID, domain.EraseBankDetails{
			TransferID: testTransferID, ErasedBy: "compliance-bob", ErasedAt: t2.Add(time.Second),
		}, domain.DecideEraseBankDetails).
		ThenNoEvents()

	// Rule 12: PlanLedgerConfirmation ignores entries without source_transfer_id.
	if got := domain.PlanLedgerConfirmation(domain.JournalEntryPostedNotice{
		EntryID: testEntryID, Currency: "USD", TotalMinor: 100, PostedAt: t2,
	}); got != nil {
		t.Fatalf("expected nil confirmation for manual entry, got %+v", got)
	}
	if got := domain.PlanLedgerConfirmation(domain.JournalEntryPostedNotice{
		EntryID: testEntryID, SourceTransferID: testTransferID, Currency: "USD", TotalMinor: 25000, PostedAt: t2,
	}); got == nil || got.TransferID != testTransferID {
		t.Fatalf("expected confirmation for transfer-linked entry, got %+v", got)
	}
}
