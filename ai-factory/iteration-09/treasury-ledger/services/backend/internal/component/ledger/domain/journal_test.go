package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/treasury-ledger/internal/component/ledger/domain"
	eventsv1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
)

func TestJournalEntryRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialJournalEntry, domain.EvolveJournalEntry)
	settledAt := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	postedAt := settledAt.Add(2 * time.Second)
	valid := func() domain.PostSettlement {
		return domain.PostSettlement{
			TransferID:      "transfer-1",
			DebitAccountID:  " customer_funds:customer-1 ",
			CreditAccountID: "settlement_clearing:USD",
			AmountMinor:     12500,
			Currency:        "USD",
			SettledAt:       settledAt,
			PostedAt:        postedAt,
		}
	}

	t.Run("rules 2-4 and 7-10 valid posting emits event", func(t *testing.T) {
		spec.When("transfer-1", valid(), domain.DecidePostSettlement).
			Then(eventsv1.SettlementPosted{
				TransferID:      "transfer-1",
				DebitAccountID:  "customer_funds:customer-1",
				CreditAccountID: "settlement_clearing:USD",
				AmountMinor:     12500,
				Currency:        "USD",
				SettledAt:       settledAt,
				PostedAt:        postedAt,
			}).
			ThenState(func(state domain.JournalEntry) {
				if !state.Posted {
					t.Fatal("state should be posted")
				}
				if state.Version != 1 {
					t.Fatalf("version = %d, want 1", state.Version)
				}
			})
	})

	t.Run("rule 3 repeated posting is noop", func(t *testing.T) {
		posted := eventsv1.SettlementPosted{
			TransferID:      "transfer-1",
			DebitAccountID:  "customer_funds:customer-1",
			CreditAccountID: "settlement_clearing:USD",
			AmountMinor:     12500,
			Currency:        "USD",
			SettledAt:       settledAt,
			PostedAt:        postedAt,
		}
		spec.Given(posted).When("transfer-1", valid(), domain.DecidePostSettlement).ThenNoEvents()
	})

	t.Run("rule 2 amount boundaries", func(t *testing.T) {
		for _, amount := range []int64{0, -1} {
			cmd := valid()
			cmd.AmountMinor = amount
			spec.When("transfer-1", cmd, domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidAmount)
		}
		cmd := valid()
		cmd.AmountMinor = 1
		spec.When("transfer-1", cmd, domain.DecidePostSettlement).Then(eventsv1.SettlementPosted{
			TransferID:      "transfer-1",
			DebitAccountID:  "customer_funds:customer-1",
			CreditAccountID: "settlement_clearing:USD",
			AmountMinor:     1,
			Currency:        "USD",
			SettledAt:       settledAt,
			PostedAt:        postedAt,
		})
	})

	t.Run("rule 15 transfer identifier must be non-empty and stream-consistent", func(t *testing.T) {
		spec.When("", valid(), domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidTransferID)
		spec.When("   ", valid(), domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidTransferID)

		emptyCommand := valid()
		emptyCommand.TransferID = ""
		spec.When("transfer-1", emptyCommand, domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidTransferID)

		mismatchedCommand := valid()
		mismatchedCommand.TransferID = "transfer-2"
		spec.When("transfer-1", mismatchedCommand, domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidTransferID)
	})

	t.Run("rule 2 invalid currency", func(t *testing.T) {
		cmd := valid()
		cmd.Currency = "US"
		spec.When("transfer-1", cmd, domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidCurrency)
	})

	t.Run("rule 2 invalid accounts", func(t *testing.T) {
		cmd := valid()
		cmd.DebitAccountID = " "
		spec.When("transfer-1", cmd, domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidAccounts)

		cmd = valid()
		cmd.CreditAccountID = cmd.DebitAccountID
		spec.When("transfer-1", cmd, domain.DecidePostSettlement).ThenErrorIs(domain.ErrInvalidAccounts)
	})
}
