package domain_test

import (
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

const (
	acctA      = "11111111-1111-4111-8111-111111111111"
	acctB      = "22222222-2222-4222-8222-222222222222"
	entryID1   = "33333333-3333-4333-8333-333333333333"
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

func TestJournalEntryRulesAndPolicy(t *testing.T) {
	spec := spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry)
	src := transferID
	cmd := domain.PostJournalEntry{
		EntryID:          entryID1,
		SourceTransferID: transferID,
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
	postedEv := eventsv1.JournalEntryPosted{
		EntryID:          entryID1,
		SourceTransferID: &src,
		IdempotencyKey:   "transfer:" + transferID,
		Currency:         "USD",
		TotalMinor:       10000,
		Description:      "settlement",
		PostedBy:         "op-alice",
		PostedAt:         nowUTC(),
		Lines: []eventsv1.JournalLine{
			{AccountID: acctB, Direction: domain.DirectionDebit, AmountMinor: 10000, Currency: "USD"},
			{AccountID: acctA, Direction: domain.DirectionCredit, AmountMinor: 10000, Currency: "USD"},
		},
	}

	// Rules 4 & 5: balanced entry posts.
	spec.Given().
		When(entryID1, cmd, domain.DecidePostJournalEntry).
		Then(postedEv).
		ThenState(func(s domain.JournalEntry) {
			if !s.Posted || s.TotalMinor != 10000 {
				t.Fatalf("unexpected state: %+v", s)
			}
		})

	// Rule 5: unbalanced, currency mismatch, fewer than 2 lines.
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

	single := cmd
	single.Lines = cmd.Lines[:1]
	spec.Given().When(entryID1, single, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrInvalidJournalEntry)

	// Rule 7: identical replay -> noop (even with reversed line order).
	reordered := cmd
	reordered.Lines = []domain.JournalLineInput{cmd.Lines[1], cmd.Lines[0]}
	spec.Given(postedEv).When(entryID1, reordered, domain.DecidePostJournalEntry).ThenNoEvents()

	// Rule 7: conflicting replay -> conflict.
	conflict := cmd
	conflict.Lines = []domain.JournalLineInput{
		{AccountID: acctB, Direction: domain.DirectionDebit, AmountMinor: 10001, Currency: "USD"},
		{AccountID: acctA, Direction: domain.DirectionCredit, AmountMinor: 10001, Currency: "USD"},
	}
	spec.Given(postedEv).When(entryID1, conflict, domain.DecidePostJournalEntry).ThenErrorIs(domain.ErrJournalEntryConflict)

	// Rule 9: JournalPostingPolicy deterministic entry ID & legs.
	planned := domain.PlanJournalPosting(domain.TransferSettledNotice{
		TransferID:           transferID,
		SourceAccountID:      acctA,
		DestinationAccountID: acctB,
		AmountMinor:          5000,
		Currency:             "USD",
		ProviderRef:          "prov-1",
		SettledAt:            nowUTC(),
	})
	if planned.IdempotencyKey != "transfer:"+transferID {
		t.Fatalf("unexpected idempotency key: %q", planned.IdempotencyKey)
	}
	if planned.EntryID != domain.DeterministicEntryIDForTransfer(transferID) {
		t.Fatalf("entry ID not deterministic")
	}
	if len(planned.Lines) != 2 || planned.Lines[0].Direction != domain.DirectionDebit || planned.Lines[0].AccountID != acctB {
		t.Fatalf("expected debit on destination account, got %+v", planned.Lines)
	}
	if planned.Lines[1].Direction != domain.DirectionCredit || planned.Lines[1].AccountID != acctA {
		t.Fatalf("expected credit on source account, got %+v", planned.Lines)
	}
}
