package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

func TestLedgerDomain(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	acctA := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	acctB := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	entryID := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	transferID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	opened := eventsv1.AccountOpened{
		AccountID:   acctA,
		Code:        "1000-USD",
		Name:        "Operating Cash USD",
		AccountType: "ASSET",
		Currency:    "USD",
		OpenedAt:    now,
	}

	posted := eventsv1.JournalEntryPosted{
		EntryID:           entryID,
		TransferID:        transferID,
		DebitAccountID:    acctA,
		CreditAccountID:   acctB,
		AmountCents:       25000,
		Currency:          "USD",
		ProviderReference: "prov-1",
		PostedAt:          now,
	}

	t.Run("open account happy path", func(t *testing.T) {
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			When(acctA.String(), domain.OpenAccount{
				AccountID:   acctA,
				Code:        "1000-USD",
				Name:        "Operating Cash USD",
				AccountType: "ASSET",
				Currency:    "USD",
				OpenedAt:    now,
			}, domain.DecideOpenAccount).
			Then(opened)
	})

	t.Run("open account unsupported currency rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			When(acctA.String(), domain.OpenAccount{
				AccountID:   acctA,
				Code:        "1000-JPY",
				Name:        "Cash JPY",
				AccountType: "ASSET",
				Currency:    "JPY",
				OpenedAt:    now,
			}, domain.DecideOpenAccount).
			ThenErrorIs(domain.ErrUnsupportedCurrency)
	})

	t.Run("open account invalid type rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialAccount, domain.EvolveAccount).
			When(acctA.String(), domain.OpenAccount{
				AccountID:   acctA,
				Code:        "1000-USD",
				Name:        "Bad Type",
				AccountType: "BOGUS",
				Currency:    "USD",
				OpenedAt:    now,
			}, domain.DecideOpenAccount).
			ThenErrorIs(domain.ErrInvalidAccountType)
	})

	t.Run("post settlement entry happy path", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			When(transferID.String(), domain.PostSettlementEntry{
				EntryID:           entryID,
				TransferID:        transferID,
				DebitAccountID:    acctA,
				CreditAccountID:   acctB,
				AmountCents:       25000,
				Currency:          "USD",
				ProviderReference: "prov-1",
				PostedAt:          now,
			}, domain.DecidePostSettlementEntry).
			Then(posted)
	})

	t.Run("duplicate settlement entry is noop", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			Given(posted).
			When(transferID.String(), domain.PostSettlementEntry{
				EntryID:           entryID,
				TransferID:        transferID,
				DebitAccountID:    acctA,
				CreditAccountID:   acctB,
				AmountCents:       25000,
				Currency:          "USD",
				ProviderReference: "prov-1",
				PostedAt:          now,
			}, domain.DecidePostSettlementEntry).
			Then()
	})

	t.Run("same debit and credit account rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry).
			When(transferID.String(), domain.PostSettlementEntry{
				EntryID:           entryID,
				TransferID:        transferID,
				DebitAccountID:    acctA,
				CreditAccountID:   acctA,
				AmountCents:       25000,
				Currency:          "USD",
				ProviderReference: "prov-1",
				PostedAt:          now,
			}, domain.DecidePostSettlementEntry).
			ThenErrorIs(domain.ErrSameAccount)
	})
}
