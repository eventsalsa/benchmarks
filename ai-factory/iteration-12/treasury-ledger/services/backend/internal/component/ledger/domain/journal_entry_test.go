package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

func TestJournalEntryDeciderAndPolicy(t *testing.T) {
	now := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	posted := eventsv1.JournalEntryPosted{
		EntryID:              "tr-1",
		TransferID:           "tr-1",
		SourceAccountID:      "acc-1",
		DestinationAccountID: "acc-2",
		AmountCents:          5000,
		Currency:             "USD",
		PostedAt:             now,
	}

	spec := spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry)

	t.Run("post balanced entry via settlement policy", func(t *testing.T) {
		cmd := domain.ApplySettlementPolicy(domain.TransferSettledNotice{
			TransferID:           "tr-1",
			SourceAccountID:      "acc-1",
			DestinationAccountID: "acc-2",
			AmountCents:          5000,
			Currency:             "USD",
			SettledAt:            now,
		})
		spec.Given().When(cmd.EntryID, cmd, domain.DecidePostTransferEntry).Then(posted).ThenState(func(s domain.JournalEntry) {
			if !s.Posted {
				t.Fatalf("expected entry to be posted")
			}
		})
	})

	t.Run("duplicate settlement entry is idempotent noop", func(t *testing.T) {
		spec.Given(posted).When("tr-1", domain.PostTransferEntry{
			EntryID: "tr-1", TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2",
			AmountCents: 5000, Currency: "USD", PostedAt: now.Add(time.Minute),
		}, domain.DecidePostTransferEntry).ThenNoEvents()
	})

	t.Run("reject invalid entries", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.PostTransferEntry
		}{
			{"zero amount", domain.PostTransferEntry{EntryID: "tr-1", TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 0, Currency: "USD", PostedAt: now}},
			{"same account", domain.PostTransferEntry{EntryID: "tr-1", TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-1", AmountCents: 100, Currency: "USD", PostedAt: now}},
			{"bad currency", domain.PostTransferEntry{EntryID: "tr-1", TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 100, Currency: "usd", PostedAt: now}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.Given().When("tr-1", tc.cmd, domain.DecidePostTransferEntry).ThenErrorIs(domain.ErrInvalidEntry)
			})
		}
	})
}
