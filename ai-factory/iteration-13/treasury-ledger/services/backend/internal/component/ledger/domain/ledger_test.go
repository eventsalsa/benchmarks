package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

func TestAccountDecider(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	opened := eventsv1.AccountOpened{
		AccountID:      "acc-1",
		OwnerName:      "Operating USD",
		AccountNumber:  "9876543210",
		RoutingNumber:  "021000021",
		AccountType:    "treasury",
		Currency:       "USD",
		AllowOverdraft: false,
		OpenedAt:       now,
	}

	t.Run("rule_2_open_account_valid", func(t *testing.T) {
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given().
			When("acc-1", domain.OpenAccount{
				AccountID: "acc-1", OwnerName: "Operating USD",
				AccountNumber: "9876543210", RoutingNumber: "021000021",
				AccountType: "treasury", Currency: "USD", OpenedAt: now,
			}, domain.DecideOpenAccount).
			Then(opened).
			ThenState(func(s domain.Account) {
				if s.Status != domain.AccountStatusActive {
					t.Fatalf("status = %s, want active", s.Status)
				}
			})
	})

	t.Run("rule_2_open_account_invalid_rejected", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.OpenAccount
		}{
			{
				name: "invalid_type",
				cmd: domain.OpenAccount{
					AccountID: "acc-1", OwnerName: "Operating USD",
					AccountNumber: "9876543210", RoutingNumber: "021000021",
					AccountType: "invalid", Currency: "USD", OpenedAt: now,
				},
			},
			{
				name: "empty_owner",
				cmd: domain.OpenAccount{
					AccountID: "acc-1", OwnerName: "",
					AccountNumber: "9876543210", RoutingNumber: "021000021",
					AccountType: "treasury", Currency: "USD", OpenedAt: now,
				},
			},
			{
				name: "empty_account_number",
				cmd: domain.OpenAccount{
					AccountID: "acc-1", OwnerName: "Operating USD",
					AccountNumber: "", RoutingNumber: "021000021",
					AccountType: "treasury", Currency: "USD", OpenedAt: now,
				},
			},
			{
				name: "empty_routing_number",
				cmd: domain.OpenAccount{
					AccountID: "acc-1", OwnerName: "Operating USD",
					AccountNumber: "9876543210", RoutingNumber: "",
					AccountType: "treasury", Currency: "USD", OpenedAt: now,
				},
			},
			{
				name: "invalid_currency",
				cmd: domain.OpenAccount{
					AccountID: "acc-1", OwnerName: "Operating USD",
					AccountNumber: "9876543210", RoutingNumber: "021000021",
					AccountType: "treasury", Currency: "usd", OpenedAt: now,
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
					Given().
					When("acc-1", tc.cmd, domain.DecideOpenAccount).
					ThenErrorIs(domain.ErrInvalidAccountRequest)
			})
		}
	})

	t.Run("rule_3_duplicate_existing_stream_rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened).
			When("acc-1", domain.OpenAccount{
				AccountID: "acc-1", OwnerName: "Operating USD",
				AccountNumber: "9876543210", RoutingNumber: "021000021",
				AccountType: "treasury", Currency: "USD", OpenedAt: now,
			}, domain.DecideOpenAccount).
			ThenErrorIs(domain.ErrDuplicateAccount)
	})

	t.Run("rule_5_freeze_only_active", func(t *testing.T) {
		frozen := eventsv1.AccountFrozen{AccountID: "acc-1", Reason: "compliance", FrozenAt: now.Add(time.Minute)}
		closed := eventsv1.AccountClosed{AccountID: "acc-1", ClosedAt: now.Add(time.Minute)}
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened).
			When("acc-1", domain.FreezeAccount{AccountID: "acc-1", Reason: "compliance", FrozenAt: frozen.FrozenAt}, domain.DecideFreezeAccount).
			Then(frozen)

		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened, frozen).
			When("acc-1", domain.FreezeAccount{AccountID: "acc-1", Reason: "again", FrozenAt: frozen.FrozenAt}, domain.DecideFreezeAccount).
			ThenErrorIs(domain.ErrAccountNotActive)

		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened, closed).
			When("acc-1", domain.FreezeAccount{AccountID: "acc-1", Reason: "closed", FrozenAt: frozen.FrozenAt}, domain.DecideFreezeAccount).
			ThenErrorIs(domain.ErrAccountNotActive)
	})

	t.Run("rule_5_close_requires_zero_balance", func(t *testing.T) {
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened).
			When("acc-1", domain.CloseAccount{AccountID: "acc-1", PostedBalance: 100, ClosedAt: now.Add(time.Minute)}, domain.DecideCloseAccount).
			ThenErrorIs(domain.ErrAccountNonZeroBalance)

		closed := eventsv1.AccountClosed{AccountID: "acc-1", ClosedAt: now.Add(time.Minute)}
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened).
			When("acc-1", domain.CloseAccount{AccountID: "acc-1", PostedBalance: 0, ClosedAt: closed.ClosedAt}, domain.DecideCloseAccount).
			Then(closed)

		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			Given(opened, closed).
			When("acc-1", domain.CloseAccount{AccountID: "acc-1", PostedBalance: 0, ClosedAt: closed.ClosedAt.Add(time.Minute)}, domain.DecideCloseAccount).
			ThenErrorIs(domain.ErrAccountNotActive)
	})
}

func TestJournalEntryDecider(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	activeUSD := func(id string) domain.AccountRef {
		return domain.AccountRef{AccountID: id, Currency: "USD", Status: domain.AccountStatusActive, Exists: true}
	}
	posted := eventsv1.JournalEntryPosted{
		JournalEntryID:  "tx-1",
		TransferID:      "tx-1",
		DebitAccountID:  "acc-src",
		CreditAccountID: "acc-dst",
		AmountMinor:     50000,
		Currency:        "USD",
		ProviderRef:     "prov-1",
		PostedAt:        now,
	}

	t.Run("rule_6_7_balanced_posting_allows_overdraft_in_r1", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-1", domain.PostJournalEntry{
				JournalEntryID: "tx-1", TransferID: "tx-1",
				DebitAccountID: "acc-src", CreditAccountID: "acc-dst",
				AmountMinor: 50000, Currency: "USD", ProviderRef: "prov-1", PostedAt: now,
				DebitAccount: activeUSD("acc-src"), CreditAccount: activeUSD("acc-dst"),
			}, domain.DecidePostJournalEntry).
			Then(posted)
	})

	t.Run("rule_8_duplicate_transfer_id_noop", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given(posted).
			When("tx-1", domain.PostJournalEntry{
				JournalEntryID: "tx-1", TransferID: "tx-1",
				DebitAccountID: "acc-src", CreditAccountID: "acc-dst",
				AmountMinor: 50000, Currency: "USD", ProviderRef: "prov-1", PostedAt: now,
				DebitAccount: activeUSD("acc-src"), CreditAccount: activeUSD("acc-dst"),
			}, domain.DecidePostJournalEntry).
			ThenNoEvents()
	})

	t.Run("rule_7_rejections", func(t *testing.T) {
		// Unbalanced: same account
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-2", domain.PostJournalEntry{
				JournalEntryID: "tx-2", TransferID: "tx-2",
				DebitAccountID: "acc-1", CreditAccountID: "acc-1",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-2", PostedAt: now,
				DebitAccount: activeUSD("acc-1"), CreditAccount: activeUSD("acc-1"),
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrUnbalancedJournalEntry)

		// Unbalanced: non-positive amount
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-3", domain.PostJournalEntry{
				JournalEntryID: "tx-3", TransferID: "tx-3",
				DebitAccountID: "acc-1", CreditAccountID: "acc-2",
				AmountMinor: -10, Currency: "USD", ProviderRef: "prov-3", PostedAt: now,
				DebitAccount: activeUSD("acc-1"), CreditAccount: activeUSD("acc-2"),
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrUnbalancedJournalEntry)

		// Currency mismatch
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-4", domain.PostJournalEntry{
				JournalEntryID: "tx-4", TransferID: "tx-4",
				DebitAccountID: "acc-1", CreditAccountID: "acc-2",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-4", PostedAt: now,
				DebitAccount:  domain.AccountRef{AccountID: "acc-1", Currency: "EUR", Status: domain.AccountStatusActive, Exists: true},
				CreditAccount: activeUSD("acc-2"),
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrCurrencyMismatch)

		// Missing account
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-5", domain.PostJournalEntry{
				JournalEntryID: "tx-5", TransferID: "tx-5",
				DebitAccountID: "acc-missing", CreditAccountID: "acc-2",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-5", PostedAt: now,
				DebitAccount:  domain.AccountRef{AccountID: "acc-missing", Exists: false},
				CreditAccount: activeUSD("acc-2"),
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrAccountNotFoundOrInactive)

		// Closed debit account
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-6", domain.PostJournalEntry{
				JournalEntryID: "tx-6", TransferID: "tx-6",
				DebitAccountID: "acc-1", CreditAccountID: "acc-2",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-6", PostedAt: now,
				DebitAccount:  domain.AccountRef{AccountID: "acc-1", Currency: "USD", Status: domain.AccountStatusClosed, Exists: true},
				CreditAccount: activeUSD("acc-2"),
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrAccountNotFoundOrInactive)

		// Credit-side currency mismatch
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-7", domain.PostJournalEntry{
				JournalEntryID: "tx-7", TransferID: "tx-7",
				DebitAccountID: "acc-1", CreditAccountID: "acc-2",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-7", PostedAt: now,
				DebitAccount:  activeUSD("acc-1"),
				CreditAccount: domain.AccountRef{AccountID: "acc-2", Currency: "EUR", Status: domain.AccountStatusActive, Exists: true},
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrCurrencyMismatch)

		// Credit-side missing account
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-8", domain.PostJournalEntry{
				JournalEntryID: "tx-8", TransferID: "tx-8",
				DebitAccountID: "acc-1", CreditAccountID: "acc-missing",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-8", PostedAt: now,
				DebitAccount:  activeUSD("acc-1"),
				CreditAccount: domain.AccountRef{AccountID: "acc-missing", Exists: false},
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrAccountNotFoundOrInactive)

		// Credit-side closed account
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When("tx-9", domain.PostJournalEntry{
				JournalEntryID: "tx-9", TransferID: "tx-9",
				DebitAccountID: "acc-1", CreditAccountID: "acc-2",
				AmountMinor: 100, Currency: "USD", ProviderRef: "prov-9", PostedAt: now,
				DebitAccount:  activeUSD("acc-1"),
				CreditAccount: domain.AccountRef{AccountID: "acc-2", Currency: "USD", Status: domain.AccountStatusClosed, Exists: true},
			}, domain.DecidePostJournalEntry).
			ThenErrorIs(domain.ErrAccountNotFoundOrInactive)
	})
}

func TestReversalJournalEntryDecider(t *testing.T) {
	now := time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)
	activeUSD := func(id string) domain.AccountRef {
		return domain.AccountRef{AccountID: id, Currency: "USD", Status: domain.AccountStatusActive, Exists: true}
	}
	revID := domain.ReversalStreamID("tx-1")
	if revID == "tx-1" {
		t.Fatal("reversal stream ID must be distinct from settlement stream ID")
	}
	if revID != domain.ReversalStreamID("tx-1") {
		t.Fatal("reversal stream ID must be deterministic")
	}

	notice := domain.ReversedTransferNotice{
		TransferID:           "tx-1",
		SourceAccountID:      "acc-src",
		DestinationAccountID: "acc-dst",
		AmountMinor:          50000,
		Currency:             "USD",
		ProviderRef:          "prov-1",
		ReversedBy:           "approver-1",
		Reason:               "duplicate wire",
		ReversedAt:           now,
	}
	planned := domain.PlanPostReversalJournalEntry(notice, activeUSD("acc-dst"), activeUSD("acc-src"), now)
	if planned.DebitAccountID != "acc-dst" || planned.CreditAccountID != "acc-src" {
		t.Fatalf("expected swapped debit/credit, got debit=%s credit=%s", planned.DebitAccountID, planned.CreditAccountID)
	}
	expected := eventsv1.ReversalJournalEntryPosted{
		JournalEntryID:  revID,
		TransferID:      "tx-1",
		DebitAccountID:  "acc-dst",
		CreditAccountID: "acc-src",
		AmountMinor:     50000,
		Currency:        "USD",
		ProviderRef:     "prov-1",
		ReversedBy:      "approver-1",
		Reason:          "duplicate wire",
		PostedAt:        now,
	}

	t.Run("reversal_posts_swapped_balanced_entry", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When(revID, planned, domain.DecidePostReversalJournalEntry).
			Then(expected).
			ThenState(func(s domain.JournalEntry) {
				if !s.Posted || s.EntryType != domain.EntryTypeReversal || s.Reason != "duplicate wire" {
					t.Fatalf("unexpected reversal state: %+v", s)
				}
			})
	})

	t.Run("duplicate_reversal_is_noop", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given(expected).
			When(revID, planned, domain.DecidePostReversalJournalEntry).
			ThenNoEvents()
	})

	t.Run("reversal_rejections", func(t *testing.T) {
		badSame := planned
		badSame.CreditAccountID = badSame.DebitAccountID
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When(revID, badSame, domain.DecidePostReversalJournalEntry).
			ThenErrorIs(domain.ErrUnbalancedJournalEntry)

		badCcy := planned
		badCcy.DebitAccount = domain.AccountRef{AccountID: "acc-dst", Currency: "EUR", Status: domain.AccountStatusActive, Exists: true}
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When(revID, badCcy, domain.DecidePostReversalJournalEntry).
			ThenErrorIs(domain.ErrCurrencyMismatch)

		badClosed := planned
		badClosed.CreditAccount = domain.AccountRef{AccountID: "acc-src", Currency: "USD", Status: domain.AccountStatusClosed, Exists: true}
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When(revID, badClosed, domain.DecidePostReversalJournalEntry).
			ThenErrorIs(domain.ErrAccountNotFoundOrInactive)

		badReason := planned
		badReason.Reason = ""
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given().
			When(revID, badReason, domain.DecidePostReversalJournalEntry).
			ThenErrorIs(domain.ErrUnbalancedJournalEntry)
	})
}
