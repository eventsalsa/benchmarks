package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

func TestAccountDecider(t *testing.T) {
	now := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	opened := eventsv1.AccountOpened{
		AccountID:     "acc-1",
		OwnerName:     "Treasury Ops",
		Currency:      "USD",
		AccountNumber: "1234567890",
		RoutingNumber: "021000021",
		OpenedAt:      now,
	}

	spec := spectest.For(t, domain.InitialAccount, domain.EvolveAccount)

	t.Run("open valid account", func(t *testing.T) {
		spec.Given().When("acc-1", domain.OpenAccount{
			AccountID:     "acc-1",
			OwnerName:     "Treasury Ops",
			Currency:      "USD",
			AccountNumber: "1234567890",
			RoutingNumber: "021000021",
			OpenedAt:      now,
		}, domain.DecideOpenAccount).Then(opened).ThenState(func(s domain.Account) {
			if !s.Opened {
				t.Fatalf("expected account to be opened")
			}
		})
	})

	t.Run("reject duplicate account", func(t *testing.T) {
		spec.Given(opened).When("acc-1", domain.OpenAccount{
			AccountID: "acc-1", OwnerName: "Dup", Currency: "USD",
			AccountNumber: "1234567890", RoutingNumber: "021000021", OpenedAt: now,
		}, domain.DecideOpenAccount).ThenErrorIs(domain.ErrAccountExists)
	})

	t.Run("reject invalid account fields", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.OpenAccount
		}{
			{"empty owner", domain.OpenAccount{AccountID: "acc-1", OwnerName: "", Currency: "USD", AccountNumber: "1234", RoutingNumber: "021", OpenedAt: now}},
			{"bad currency", domain.OpenAccount{AccountID: "acc-1", OwnerName: "Ops", Currency: "US", AccountNumber: "1234", RoutingNumber: "021", OpenedAt: now}},
			{"missing account number", domain.OpenAccount{AccountID: "acc-1", OwnerName: "Ops", Currency: "USD", AccountNumber: "", RoutingNumber: "021", OpenedAt: now}},
			{"missing routing number", domain.OpenAccount{AccountID: "acc-1", OwnerName: "Ops", Currency: "USD", AccountNumber: "1234", RoutingNumber: "", OpenedAt: now}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.Given().When("acc-1", tc.cmd, domain.DecideOpenAccount).ThenErrorIs(domain.ErrInvalidAccount)
			})
		}
	})
}
