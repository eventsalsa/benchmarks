package domain_test

import (
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
)

const (
	acctA      = "11111111-1111-4111-8111-111111111111"
	acctB      = "22222222-2222-4222-8222-222222222222"
	entryID1   = "33333333-3333-4333-8333-333333333333"
	entryID2   = "55555555-5555-4555-8555-555555555555"
	transferID = "44444444-4444-4444-8444-444444444444"
)

func nowUTC() time.Time {
	return time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
}

func openedEvent() eventsv1.AccountOpened {
	return eventsv1.AccountOpened{
		AccountID:   acctA,
		Code:        "1010",
		Name:        "Operating Cash",
		AccountType: domain.AccountTypeAsset,
		Currency:    "USD",
		OpenedBy:    "op-alice",
		OpenedAt:    nowUTC(),
	}
}

func TestAccountRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialAccount, domain.EvolveAccount)

	// Rules 1 & 2: open account with zero balance.
	spec.Given().
		When(acctA, domain.OpenAccount{
			AccountID: acctA, Code: "1010", Name: "Operating Cash",
			AccountType: domain.AccountTypeAsset, Currency: "USD",
			OpenedBy: "op-alice", OpenedAt: nowUTC(),
		}, domain.DecideOpenAccount).
		Then(openedEvent()).
		ThenState(func(s domain.Account) {
			if s.Status != domain.AccountStatusOpen || s.BalanceMinor != 0 {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	spec.Given().
		When(acctA, domain.OpenAccount{
			AccountID: acctA, Code: "1010", Name: "Bad Type",
			AccountType: "contra", Currency: "USD",
			OpenedBy: "op-alice", OpenedAt: nowUTC(),
		}, domain.DecideOpenAccount).
		ThenErrorIs(domain.ErrInvalidAccountRequest)

	spec.Given(openedEvent()).
		When(acctA, domain.OpenAccount{
			AccountID: acctA, Code: "1010", Name: "Dup",
			AccountType: domain.AccountTypeAsset, Currency: "USD",
			OpenedBy: "op-alice", OpenedAt: nowUTC(),
		}, domain.DecideOpenAccount).
		ThenErrorIs(domain.ErrDuplicateAccountCode)

	// Rule 3: close zero-balance account succeeds; closed/missing/non-zero fail.
	spec.Given().
		When(acctA, domain.CloseAccount{
			AccountID: acctA, ClosedBy: "op-alice", Reason: "unused", ClosedAt: nowUTC(),
		}, domain.DecideCloseAccount).
		ThenErrorIs(domain.ErrAccountNotFound)

	closedEv := eventsv1.AccountClosed{
		AccountID: acctA, ClosedBy: "op-alice", Reason: "unused", ClosedAt: nowUTC().Add(time.Minute),
	}
	spec.Given(openedEvent()).
		When(acctA, domain.CloseAccount{
			AccountID: acctA, ClosedBy: "op-alice", Reason: "unused", ClosedAt: nowUTC().Add(time.Minute),
		}, domain.DecideCloseAccount).
		Then(closedEv).
		ThenState(func(s domain.Account) {
			if s.Status != domain.AccountStatusClosed {
				t.Fatalf("expected closed, got %q", s.Status)
			}
		})

	spec.Given(openedEvent(), closedEv).
		When(acctA, domain.CloseAccount{
			AccountID: acctA, ClosedBy: "op-alice", Reason: "again", ClosedAt: nowUTC().Add(2 * time.Minute),
		}, domain.DecideCloseAccount).
		ThenErrorIs(domain.ErrAccountAlreadyClosed)

	nonZero := domain.EvolveAccount(domain.InitialAccount(acctA), openedEvent())
	nonZero.BalanceMinor = 100
	if _, err := domain.DecideCloseAccount(nonZero, domain.CloseAccount{
		AccountID: acctA, ClosedBy: "op-alice", Reason: "nonzero", ClosedAt: nowUTC().Add(time.Minute),
	}); !errors.Is(err, domain.ErrAccountBalanceNonZero) {
		t.Fatalf("expected ErrAccountBalanceNonZero, got %v", err)
	}

	// Rule 8: accounting polarity.
	if got := domain.ComputeBalanceMinor(domain.AccountTypeAsset, 500, 200); got != 300 {
		t.Fatalf("asset polarity got %d want 300", got)
	}
	if got := domain.ComputeBalanceMinor(domain.AccountTypeExpense, 500, 200); got != 300 {
		t.Fatalf("expense polarity got %d want 300", got)
	}
	if got := domain.ComputeBalanceMinor(domain.AccountTypeLiability, 200, 500); got != 300 {
		t.Fatalf("liability polarity got %d want 300", got)
	}
	if got := domain.ComputeBalanceMinor(domain.AccountTypeEquity, 200, 500); got != 300 {
		t.Fatalf("equity polarity got %d want 300", got)
	}
	if got := domain.ComputeBalanceMinor(domain.AccountTypeRevenue, 200, 500); got != 300 {
		t.Fatalf("revenue polarity got %d want 300", got)
	}
}

func TestJournalEntryRulesUpcastAndPolicies(t *testing.T) {
	spec := spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry)
	src := transferID
	rev := entryID1

	cmd := domain.PostJournalEntry{
		EntryID:          entryID1,
		SourceTransferID: transferID,
		EntryType:        domain.EntryTypeSettlement,
		IdempotencyKey:   "transfer:" + transferID,
		Currency:         "USD",
		Description:      "settlement",
		PostedBy:         "op-alice",
		PostedAt:         nowUTC(),
		Lines: []domain.JournalLineInput{
			{AccountID: acctB, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "USD"},
			{AccountID: acctA, Direction: domain.DirectionCredit, AmountMinor: 10000, Currency: "USD"},
		},
	}
	postedV2 := eventsv2.JournalEntryPosted{
		EntryID:          entryID1,
		SourceTransferID: &src,
		EntryType:        domain.EntryTypeSettlement,
		IdempotencyKey:   "transfer:" + transferID,
		Currency:         "USD",
		TotalMinor:       10000,
		Description:      "settlement",
		PostedBy:         "op-alice",
		PostedAt:         nowUTC(),
		Lines: []eventsv2.JournalLine{
			{AccountID: acctB, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "USD"},
			{AccountID: acctA, Direction: domain.DirectionCredit, AmountMinor: 10000, Currency: "USD"},
		},
	}

	// Rules 4 & 5: balanced entry emits v2 with entry_type.
	spec.Given().
		When(entryID1, cmd, domain.DecidePostJournalEntry).
		Then(postedV2).
		ThenState(func(s domain.JournalEntry) {
			if !s.Posted || s.TotalMinor != 10000 || s.EntryType != domain.EntryTypeSettlement {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	// Rule 9: v1 -> v2 upcasting sets entry_type based on source_transfer_id.
	upcastSettlement := eventsv2.UpcastJournalEntryPostedV1ToV2(eventsv1.JournalEntryPosted{
		EntryID: entryID1, SourceTransferID: &src, IdempotencyKey: "k1",
		Currency: "USD", TotalMinor: 100, PostedBy: "op", PostedAt: nowUTC(),
	})
	if upcastSettlement.EntryType != domain.EntryTypeSettlement || upcastSettlement.ReversesEntryID != nil {
		t.Fatalf("expected settlement upcast, got %+v", upcastSettlement)
	}
	upcastManual := eventsv2.UpcastJournalEntryPostedV1ToV2(eventsv1.JournalEntryPosted{
		EntryID: entryID1, SourceTransferID: nil, IdempotencyKey: "k2",
		Currency: "USD", TotalMinor: 100, PostedBy: "op", PostedAt: nowUTC(),
	})
	if upcastManual.EntryType != domain.EntryTypeManual || upcastManual.ReversesEntryID != nil {
		t.Fatalf("expected manual upcast, got %+v", upcastManual)
	}

	// Rule 5: unbalanced, currency mismatch, fewer than 2 lines, invalid entry_type/reverses_entry_id.
	unbalanced := cmd
	unbalanced.Lines = []domain.JournalLineInput{
		{AccountID: acctB, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "USD"},
		{AccountID: acctA, Direction: domain.DirectionCredit, AmountMinor: 9999, Currency: "USD"},
	}
	spec.Given().When(entryID1, unbalanced, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrUnbalancedJournalEntry)

	mismatch := cmd
	mismatch.Lines = []domain.JournalLineInput{
		{AccountID: acctB, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "EUR"},
		{AccountID: acctA, Direction: domain.DirectionCredit, AmountMinor: 10000, Currency: "USD"},
	}
	spec.Given().When(entryID1, mismatch, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrCurrencyMismatch)

	badType := cmd
	badType.EntryType = "unknown"
	spec.Given().When(entryID1, badType, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrInvalidJournalEntry)

	reversalMissingTarget := cmd
	reversalMissingTarget.EntryType = domain.EntryTypeReversal
	reversalMissingTarget.ReversesEntryID = ""
	spec.Given().When(entryID1, reversalMissingTarget, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrInvalidJournalEntry)

	manualWithTarget := cmd
	manualWithTarget.EntryType = domain.EntryTypeManual
	manualWithTarget.ReversesEntryID = entryID2
	spec.Given().When(entryID1, manualWithTarget, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrInvalidJournalEntry)

	// Rule 7: identical replay -> noop; conflicting entry_type or reverses_entry_id -> conflict.
	reordered := cmd
	reordered.Lines = []domain.JournalLineInput{cmd.Lines[1], cmd.Lines[0]}
	spec.Given(postedV2).When(entryID1, reordered, domain.DecidePostJournalEntry).ThenNoEvents()

	conflictType := cmd
	conflictType.EntryType = domain.EntryTypeManual
	spec.Given(postedV2).When(entryID1, conflictType, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrJournalEntryConflict)

	conflictRev := domain.PostJournalEntry{
		EntryID: entryID1, SourceTransferID: transferID, EntryType: domain.EntryTypeReversal,
		ReversesEntryID: entryID2, IdempotencyKey: "transfer:" + transferID,
		Currency: "USD", PostedBy: "op-alice", PostedAt: nowUTC(), Lines: cmd.Lines,
	}
	spec.Given(postedV2).When(entryID1, conflictRev, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrJournalEntryConflict)

	// Reversal entry posts cleanly with reverses_entry_id.
	revCmd := domain.PostJournalEntry{
		EntryID: entryID2, SourceTransferID: transferID, EntryType: domain.EntryTypeReversal,
		ReversesEntryID: rev, IdempotencyKey: "transfer-reversal:" + transferID,
		Currency: "USD", Description: "reversal", PostedBy: "policy:ReversalPostingPolicy", PostedAt: nowUTC(),
		Lines: []domain.JournalLineInput{
			{AccountID: acctA, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "USD"},
			{AccountID: acctB, Direction: domain.DirectionCredit, AmountMinor: 10000, Currency: "USD"},
		},
	}
	spec.Given().
		When(entryID2, revCmd, domain.DecidePostJournalEntry).
		Then(eventsv2.JournalEntryPosted{
			EntryID: entryID2, SourceTransferID: &src, EntryType: domain.EntryTypeReversal,
			ReversesEntryID: &rev, IdempotencyKey: "transfer-reversal:" + transferID,
			Currency: "USD", TotalMinor: 10000, Description: "reversal",
			PostedBy: "policy:ReversalPostingPolicy", PostedAt: nowUTC(),
			Lines: []eventsv2.JournalLine{
				{AccountID: acctA, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "USD"},
				{AccountID: acctB, Direction: domain.DirectionCredit, AmountMinor: 10000, Currency: "USD"},
			},
		})

	// Rule 10: JournalPostingPolicy deterministic entry ID & legs.
	planned := domain.PlanJournalPosting(domain.TransferSettledNotice{
		TransferID:           transferID,
		SourceAccountID:      acctA,
		DestinationAccountID: acctB,
		AmountMinor:          5000,
		Currency:             "USD",
		ProviderRef:          "prov-1",
		SettledAt:            nowUTC(),
	})
	if planned.EntryType != domain.EntryTypeSettlement || planned.IdempotencyKey != "transfer:"+transferID {
		t.Fatalf("unexpected settlement plan: %+v", planned)
	}
	if planned.EntryID != domain.DeterministicEntryIDForTransfer(transferID) {
		t.Fatalf("settlement entry ID not deterministic")
	}

	// Rule 11: ReversalPostingPolicy swaps debit/credit legs with deterministic ID.
	revPlanned := domain.PlanReversalPosting(domain.TransferReversedNotice{
		TransferID:             transferID,
		OriginalJournalEntryID: entryID1,
		SourceAccountID:        acctA,
		DestinationAccountID:   acctB,
		AmountMinor:            5000,
		Currency:               "USD",
		ReversedBy:             "approver-bob",
		Reason:                 "duplicate charge",
		ReversedAt:             nowUTC(),
	})
	if revPlanned.EntryType != domain.EntryTypeReversal || revPlanned.ReversesEntryID != entryID1 {
		t.Fatalf("unexpected reversal plan metadata: %+v", revPlanned)
	}
	if revPlanned.IdempotencyKey != "transfer-reversal:"+transferID {
		t.Fatalf("unexpected reversal idempotency key: %q", revPlanned.IdempotencyKey)
	}
	if revPlanned.EntryID != domain.DeterministicReversalEntryIDForTransfer(transferID) || revPlanned.EntryID == planned.EntryID {
		t.Fatalf("reversal entry ID must be deterministic and distinct from settlement entry ID")
	}
	if len(revPlanned.Lines) != 2 || revPlanned.Lines[0].Direction != domain.DirectionDebit || revPlanned.Lines[0].AccountID != acctA {
		t.Fatalf("expected reversal debit on source account, got %+v", revPlanned.Lines)
	}
	if revPlanned.Lines[1].Direction != domain.DirectionCredit || revPlanned.Lines[1].AccountID != acctB {
		t.Fatalf("expected reversal credit on destination account, got %+v", revPlanned.Lines)
	}
}
