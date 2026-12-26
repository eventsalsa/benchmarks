package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

func TestTransferDecider(t *testing.T) {
	now := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	settledAt := now.Add(time.Minute)

	initiated := eventsv1.TransferInitiated{
		TransferID:           "tr-1",
		SourceAccountID:      "acc-1",
		DestinationAccountID: "acc-2",
		AmountCents:          5000,
		Currency:             "USD",
		AccountNumber:        "1234567890",
		RoutingNumber:        "021000021",
		ExternalReference:    "ref-1",
		InitiatedAt:          now,
	}

	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)

	t.Run("initiate valid transfer", func(t *testing.T) {
		spec.Given().When("tr-1", domain.InitiateTransfer{
			TransferID:           "tr-1",
			SourceAccountID:      "acc-1",
			DestinationAccountID: "acc-2",
			AmountCents:          5000,
			Currency:             "USD",
			AccountNumber:        "1234567890",
			RoutingNumber:        "021000021",
			ExternalReference:    "ref-1",
			InitiatedAt:          now,
		}, domain.DecideInitiate).Then(initiated).ThenState(func(s domain.Transfer) {
			if s.Status != domain.StatusPending {
				t.Fatalf("got status %q, want pending", s.Status)
			}
		})
	})

	t.Run("reject invalid transfer amount currency same account and missing bank details", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.InitiateTransfer
		}{
			{"zero amount", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 0, Currency: "USD", AccountNumber: "1234", RoutingNumber: "021", ExternalReference: "ref", InitiatedAt: now}},
			{"negative amount", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: -10, Currency: "USD", AccountNumber: "1234", RoutingNumber: "021", ExternalReference: "ref", InitiatedAt: now}},
			{"same account", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-1", AmountCents: 100, Currency: "USD", AccountNumber: "1234", RoutingNumber: "021", ExternalReference: "ref", InitiatedAt: now}},
			{"bad currency", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 100, Currency: "usd", AccountNumber: "1234", RoutingNumber: "021", ExternalReference: "ref", InitiatedAt: now}},
			{"missing account number", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 100, Currency: "USD", AccountNumber: "", RoutingNumber: "021", ExternalReference: "ref", InitiatedAt: now}},
			{"missing routing number", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 100, Currency: "USD", AccountNumber: "1234", RoutingNumber: "", ExternalReference: "ref", InitiatedAt: now}},
			{"missing reference", domain.InitiateTransfer{TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2", AmountCents: 100, Currency: "USD", AccountNumber: "1234", RoutingNumber: "021", ExternalReference: "", InitiatedAt: now}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.Given().When("tr-1", tc.cmd, domain.DecideInitiate).ThenErrorIs(domain.ErrInvalidTransfer)
			})
		}
	})

	t.Run("reject duplicate initiate", func(t *testing.T) {
		spec.Given(initiated).When("tr-1", domain.InitiateTransfer{
			TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2",
			AmountCents: 5000, Currency: "USD", AccountNumber: "1234", RoutingNumber: "021", ExternalReference: "ref-1", InitiatedAt: now,
		}, domain.DecideInitiate).ThenErrorIs(domain.ErrAlreadyExists)
	})

	t.Run("settle pending transfer", func(t *testing.T) {
		spec.Given(initiated).When("tr-1", domain.RecordSettlement{
			TransferID:      "tr-1",
			ProviderEventID: "prov-1",
			SettledAt:       settledAt,
		}, domain.DecideRecordSettlement).Then(eventsv1.TransferSettled{
			TransferID:           "tr-1",
			SourceAccountID:      "acc-1",
			DestinationAccountID: "acc-2",
			AmountCents:          5000,
			Currency:             "USD",
			ProviderEventID:      "prov-1",
			SettledAt:            settledAt,
		})
	})

	t.Run("duplicate settlement callback is idempotent noop", func(t *testing.T) {
		settled := eventsv1.TransferSettled{
			TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2",
			AmountCents: 5000, Currency: "USD", ProviderEventID: "prov-1", SettledAt: settledAt,
		}
		spec.Given(initiated, settled).When("tr-1", domain.RecordSettlement{
			TransferID: "tr-1", ProviderEventID: "prov-1", SettledAt: settledAt.Add(time.Second),
		}, domain.DecideRecordSettlement).ThenNoEvents()
	})

	t.Run("conflicting settlement provider event id rejected", func(t *testing.T) {
		settled := eventsv1.TransferSettled{
			TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2",
			AmountCents: 5000, Currency: "USD", ProviderEventID: "prov-1", SettledAt: settledAt,
		}
		spec.Given(initiated, settled).When("tr-1", domain.RecordSettlement{
			TransferID: "tr-1", ProviderEventID: "prov-2", SettledAt: settledAt,
		}, domain.DecideRecordSettlement).ThenErrorIs(domain.ErrSettlementConflict)
	})

	t.Run("unknown transfer settlement rejected", func(t *testing.T) {
		spec.Given().When("tr-missing", domain.RecordSettlement{
			TransferID: "tr-missing", ProviderEventID: "prov-1", SettledAt: settledAt,
		}, domain.DecideRecordSettlement).ThenErrorIs(domain.ErrTransferNotFound)
	})

	t.Run("settle after failure rejected", func(t *testing.T) {
		failed := eventsv1.TransferFailed{
			TransferID: "tr-1", ProviderEventID: "prov-f", Reason: "insufficient funds", FailedAt: settledAt,
		}
		spec.Given(initiated, failed).When("tr-1", domain.RecordSettlement{
			TransferID: "tr-1", ProviderEventID: "prov-s", SettledAt: settledAt,
		}, domain.DecideRecordSettlement).ThenErrorIs(domain.ErrAlreadyFailed)
	})

	t.Run("fail pending transfer and duplicate noop", func(t *testing.T) {
		failed := eventsv1.TransferFailed{
			TransferID: "tr-1", ProviderEventID: "prov-f", Reason: "declined", FailedAt: settledAt,
		}
		spec.Given(initiated).When("tr-1", domain.RecordTransferFailure{
			TransferID: "tr-1", ProviderEventID: "prov-f", Reason: "declined", FailedAt: settledAt,
		}, domain.DecideRecordFailure).Then(failed)

		spec.Given(initiated, failed).When("tr-1", domain.RecordTransferFailure{
			TransferID: "tr-1", ProviderEventID: "prov-f", Reason: "declined", FailedAt: settledAt,
		}, domain.DecideRecordFailure).ThenNoEvents()
	})

	t.Run("fail after settlement rejected", func(t *testing.T) {
		settled := eventsv1.TransferSettled{
			TransferID: "tr-1", SourceAccountID: "acc-1", DestinationAccountID: "acc-2",
			AmountCents: 5000, Currency: "USD", ProviderEventID: "prov-1", SettledAt: settledAt,
		}
		spec.Given(initiated, settled).When("tr-1", domain.RecordTransferFailure{
			TransferID: "tr-1", ProviderEventID: "prov-f", Reason: "late fail", FailedAt: settledAt,
		}, domain.DecideRecordFailure).ThenErrorIs(domain.ErrAlreadySettled)
	})
}
