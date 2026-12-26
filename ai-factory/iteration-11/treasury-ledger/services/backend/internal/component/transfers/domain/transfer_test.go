package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

func TestTransferDomain(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	transferID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	srcID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	dstID := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	initiated := eventsv1.TransferInitiated{
		TransferID:           transferID,
		SourceAccountID:      srcID,
		DestinationAccountID: dstID,
		AmountCents:          50000,
		Currency:             "USD",
		AccountNumber:        "1234567890",
		RoutingNumber:        "021000021",
		IdempotencyKey:       "idem-1",
		InitiatedAt:          now,
	}

	settled := eventsv1.TransferSettled{
		TransferID:           transferID,
		SourceAccountID:      srcID,
		DestinationAccountID: dstID,
		AmountCents:          50000,
		Currency:             "USD",
		ProviderReference:    "prov-1",
		SettledAt:            now.Add(time.Minute),
	}

	failed := eventsv1.TransferFailed{
		TransferID:        transferID,
		ProviderReference: "prov-fail",
		Reason:            "insufficient funds",
		FailedAt:          now.Add(time.Minute),
	}

	baseInit := domain.InitiateTransfer{
		TransferID:           transferID,
		SourceAccountID:      srcID,
		DestinationAccountID: dstID,
		AmountCents:          50000,
		Currency:             "USD",
		AccountNumber:        "1234567890",
		RoutingNumber:        "021000021",
		IdempotencyKey:       "idem-1",
		InitiatedAt:          now,
	}

	t.Run("initiate happy path", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			When(transferID.String(), baseInit, domain.DecideInitiate).
			Then(initiated)
	})

	t.Run("initiate duplicate idempotency key is noop", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(initiated).
			When(transferID.String(), baseInit, domain.DecideInitiate).
			Then()
	})

	t.Run("initiate invalid amount rejected", func(t *testing.T) {
		cmd := baseInit
		cmd.AmountCents = 0
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			When(transferID.String(), cmd, domain.DecideInitiate).
			ThenErrorIs(domain.ErrInvalidAmount)
	})

	t.Run("initiate same source and destination rejected", func(t *testing.T) {
		cmd := baseInit
		cmd.DestinationAccountID = srcID
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			When(transferID.String(), cmd, domain.DecideInitiate).
			ThenErrorIs(domain.ErrSameAccount)
	})

	t.Run("initiate unsupported currency rejected", func(t *testing.T) {
		cmd := baseInit
		cmd.Currency = "GBP"
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			When(transferID.String(), cmd, domain.DecideInitiate).
			ThenErrorIs(domain.ErrUnsupportedCurrency)
	})

	t.Run("initiate invalid banking details rejected", func(t *testing.T) {
		cmd := baseInit
		cmd.AccountNumber = "12"
		cmd.RoutingNumber = "021"
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			When(transferID.String(), cmd, domain.DecideInitiate).
			ThenErrorIs(domain.ErrInvalidBankingDetails)
	})

	t.Run("settlement happy path", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(initiated).
			When(transferID.String(), domain.RecordSettlementCallback{
				TransferID:        transferID,
				ProviderReference: "prov-1",
				Outcome:           "SETTLED",
				OccurredAt:        now.Add(time.Minute),
			}, domain.DecideRecordSettlement).
			Then(settled)
	})

	t.Run("duplicate settlement is noop", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(initiated, settled).
			When(transferID.String(), domain.RecordSettlementCallback{
				TransferID:        transferID,
				ProviderReference: "prov-1",
				Outcome:           "SETTLED",
				OccurredAt:        now.Add(2 * time.Minute),
			}, domain.DecideRecordSettlement).
			Then()
	})

	t.Run("unknown transfer settlement rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			When(transferID.String(), domain.RecordSettlementCallback{
				TransferID:        transferID,
				ProviderReference: "prov-1",
				Outcome:           "SETTLED",
				OccurredAt:        now,
			}, domain.DecideRecordSettlement).
			ThenErrorIs(domain.ErrTransferNotFound)
	})

	t.Run("failed transfer records TransferFailed", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(initiated).
			When(transferID.String(), domain.RecordSettlementCallback{
				TransferID:        transferID,
				ProviderReference: "prov-fail",
				Outcome:           "FAILED",
				Reason:            "insufficient funds",
				OccurredAt:        now.Add(time.Minute),
			}, domain.DecideRecordSettlement).
			Then(failed)
	})

	t.Run("settling already failed transfer rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer).
			Given(initiated, failed).
			When(transferID.String(), domain.RecordSettlementCallback{
				TransferID:        transferID,
				ProviderReference: "prov-late",
				Outcome:           "SETTLED",
				OccurredAt:        now.Add(2 * time.Minute),
			}, domain.DecideRecordSettlement).
			ThenErrorIs(domain.ErrTransferAlreadyFailed)
	})
}
