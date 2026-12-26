package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

func testTransferSpec(t *testing.T) *spectest.Spec[domain.Transfer, any] {
	return spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)
}

func baseInitiatedEvent(tid, cid uuid.UUID, now time.Time) eventsv1.TransferInitiated {
	return eventsv1.TransferInitiated{
		TransferID:               tid,
		CustomerID:               cid,
		SourceAccountID:          "acct-src-001",
		DestinationAccountID:     "acct-dst-002",
		AmountMinor:              250000,
		Currency:                 "USD",
		BeneficiaryName:          "Alice Treasury",
		BeneficiaryAccountNumber: "123456789012",
		BeneficiaryRoutingNumber: "021000021",
		IdempotencyKey:           "idem-001",
		InitiatedAt:              now,
	}
}

func TestTransfer_InitiateTransfer(t *testing.T) {
	tid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	cid := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	t.Run("valid initiation emits TransferInitiated", func(t *testing.T) {
		testTransferSpec(t).When(
			tid.String(),
			domain.InitiateTransfer{
				TransferID:               tid,
				CustomerID:               cid,
				SourceAccountID:          "acct-src-001",
				DestinationAccountID:     "acct-dst-002",
				AmountMinor:              250000,
				Currency:                 "USD",
				BeneficiaryName:          "Alice Treasury",
				BeneficiaryAccountNumber: "123456789012",
				BeneficiaryRoutingNumber: "021000021",
				IdempotencyKey:           "idem-001",
				InitiatedAt:              now,
			},
			domain.DecideInitiateTransfer,
		).Then(baseInitiatedEvent(tid, cid, now))
	})

	t.Run("invalid inputs are rejected", func(t *testing.T) {
		cases := []struct {
			name string
			cmd  domain.InitiateTransfer
		}{
			{"nil transfer id", domain.InitiateTransfer{TransferID: uuid.Nil(), CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"nil customer id", domain.InitiateTransfer{TransferID: tid, CustomerID: uuid.Nil(), SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"zero initiated at", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k"}},
			{"zero amount", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 0, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"negative amount", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: -100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"unsupported currency", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "JPY", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"lowercase currency", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "usd", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"empty source account", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: " ", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"empty destination account", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "", AmountMinor: 100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"identical accounts", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "a", AmountMinor: 100, Currency: "EUR", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"missing beneficiary name", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "GBP", BeneficiaryName: " ", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"missing beneficiary account", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "GBP", BeneficiaryName: "n", BeneficiaryAccountNumber: " ", BeneficiaryRoutingNumber: "2", IdempotencyKey: "k", InitiatedAt: now}},
			{"missing beneficiary routing", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "GBP", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "", IdempotencyKey: "k", InitiatedAt: now}},
			{"missing idempotency key", domain.InitiateTransfer{TransferID: tid, CustomerID: cid, SourceAccountID: "a", DestinationAccountID: "b", AmountMinor: 100, Currency: "USD", BeneficiaryName: "n", BeneficiaryAccountNumber: "1", BeneficiaryRoutingNumber: "2", IdempotencyKey: "", InitiatedAt: now}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				testTransferSpec(t).When(tid.String(), tc.cmd, domain.DecideInitiateTransfer).
					ThenErrorIs(domain.ErrInvalidTransferInput)
			})
		}
	})

	t.Run("same transfer_id and same idempotency_key is idempotent no-op", func(t *testing.T) {
		testTransferSpec(t).Given(baseInitiatedEvent(tid, cid, now)).When(
			tid.String(),
			domain.InitiateTransfer{
				TransferID:               tid,
				CustomerID:               cid,
				SourceAccountID:          "acct-src-001",
				DestinationAccountID:     "acct-dst-002",
				AmountMinor:              250000,
				Currency:                 "USD",
				BeneficiaryName:          "Alice Treasury",
				BeneficiaryAccountNumber: "123456789012",
				BeneficiaryRoutingNumber: "021000021",
				IdempotencyKey:           "idem-001",
				InitiatedAt:              now,
			},
			domain.DecideInitiateTransfer,
		).ThenNoEvents()
	})

	t.Run("same transfer_id with different idempotency_key is rejected", func(t *testing.T) {
		testTransferSpec(t).Given(baseInitiatedEvent(tid, cid, now)).When(
			tid.String(),
			domain.InitiateTransfer{
				TransferID:               tid,
				CustomerID:               cid,
				SourceAccountID:          "acct-src-001",
				DestinationAccountID:     "acct-dst-002",
				AmountMinor:              250000,
				Currency:                 "USD",
				BeneficiaryName:          "Alice Treasury",
				BeneficiaryAccountNumber: "123456789012",
				BeneficiaryRoutingNumber: "021000021",
				IdempotencyKey:           "idem-different",
				InitiatedAt:              now,
			},
			domain.DecideInitiateTransfer,
		).ThenErrorIs(domain.ErrDuplicateIdempotencyKey)
	})
}

func TestTransfer_LifecycleAndErasure(t *testing.T) {
	tid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	cid := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	t0 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(1 * time.Minute)
	t2 := t0.Add(2 * time.Minute)
	t3 := t0.Add(3 * time.Minute)
	t4 := t0.Add(4 * time.Minute)

	initEv := baseInitiatedEvent(tid, cid, t0)
	subEv := eventsv1.TransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t1}
	setEv := eventsv2.TransferSettled{
		TransferID:           tid,
		CustomerID:           cid,
		SourceAccountID:      "acct-src-001",
		DestinationAccountID: "acct-dst-002",
		AmountMinor:          250000,
		Currency:             "USD",
		ProviderReference:    "prov-ref-1",
		SettlementRail:       "WIRE",
		SettlementBatchID:    "standard-2026-12-26",
		SettledAt:            t2,
	}
	failEv := eventsv1.TransferFailed{TransferID: tid, CustomerID: cid, Reason: "insufficient funds", FailedAt: t2}
	cancelEv := eventsv1.TransferCancelled{TransferID: tid, Reason: "operator abort", CancelledAt: t1}

	t.Run("submit succeeds and repeats idempotently", func(t *testing.T) {
		testTransferSpec(t).Given(initEv).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t1},
			domain.DecideMarkTransferSubmitted,
		).Then(subEv)

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t1},
			domain.DecideMarkTransferSubmitted,
		).ThenNoEvents()

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-other", SubmittedAt: t1},
			domain.DecideMarkTransferSubmitted,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t1},
			domain.DecideMarkTransferSubmitted,
		).ThenErrorIs(domain.ErrTransferNotFound)

		testTransferSpec(t).Given(initEv, failEv).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t3},
			domain.DecideMarkTransferSubmitted,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, cancelEv).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t3},
			domain.DecideMarkTransferSubmitted,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, setEv).When(
			tid.String(),
			domain.MarkTransferSubmitted{TransferID: tid, ProviderReference: "prov-ref-1", SubmittedAt: t3},
			domain.DecideMarkTransferSubmitted,
		).ThenErrorIs(domain.ErrInvalidTransferState)
	})

	t.Run("cancel allowed only when initiated", func(t *testing.T) {
		testTransferSpec(t).Given(initEv).When(
			tid.String(),
			domain.CancelTransfer{TransferID: tid, Reason: "operator abort", CancelledAt: t1},
			domain.DecideCancelTransfer,
		).Then(cancelEv)

		testTransferSpec(t).Given(initEv, cancelEv).When(
			tid.String(),
			domain.CancelTransfer{TransferID: tid, Reason: "operator abort", CancelledAt: t1},
			domain.DecideCancelTransfer,
		).ThenNoEvents()

		testTransferSpec(t).Given(initEv, cancelEv).When(
			tid.String(),
			domain.CancelTransfer{TransferID: tid, Reason: "different reason", CancelledAt: t2},
			domain.DecideCancelTransfer,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.CancelTransfer{TransferID: tid, Reason: "too late", CancelledAt: t2},
			domain.DecideCancelTransfer,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, setEv).When(
			tid.String(),
			domain.CancelTransfer{TransferID: tid, Reason: "already settled", CancelledAt: t3},
			domain.DecideCancelTransfer,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, failEv).When(
			tid.String(),
			domain.CancelTransfer{TransferID: tid, Reason: "already failed", CancelledAt: t3},
			domain.DecideCancelTransfer,
		).ThenErrorIs(domain.ErrInvalidTransferState)
	})

	t.Run("settlement idempotent and rejects failed or cancelled", func(t *testing.T) {
		testTransferSpec(t).Given(initEv).When(
			tid.String(),
			domain.RecordProviderSettlement{TransferID: tid, ProviderReference: "prov-ref-1", SettledAt: t2},
			domain.DecideRecordProviderSettlement,
		).Then(setEv)

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.RecordProviderSettlement{TransferID: tid, ProviderReference: "prov-ref-1", SettledAt: t2},
			domain.DecideRecordProviderSettlement,
		).Then(setEv)

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.RecordProviderSettlement{TransferID: tid, ProviderReference: "prov-ref-1", SettlementRail: "sepa", SettlementBatchID: "batch-eu-9", SettledAt: t2},
			domain.DecideRecordProviderSettlement,
		).Then(eventsv2.TransferSettled{
			TransferID:           tid,
			CustomerID:           cid,
			SourceAccountID:      "acct-src-001",
			DestinationAccountID: "acct-dst-002",
			AmountMinor:          250000,
			Currency:             "USD",
			ProviderReference:    "prov-ref-1",
			SettlementRail:       "SEPA",
			SettlementBatchID:    "batch-eu-9",
			SettledAt:            t2,
		})

		testTransferSpec(t).Given(initEv, subEv, setEv).When(
			tid.String(),
			domain.RecordProviderSettlement{TransferID: tid, ProviderReference: "prov-ref-1", SettledAt: t3},
			domain.DecideRecordProviderSettlement,
		).ThenNoEvents()

		testTransferSpec(t).Given(initEv, failEv).When(
			tid.String(),
			domain.RecordProviderSettlement{TransferID: tid, ProviderReference: "prov-ref-1", SettledAt: t3},
			domain.DecideRecordProviderSettlement,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, cancelEv).When(
			tid.String(),
			domain.RecordProviderSettlement{TransferID: tid, ProviderReference: "prov-ref-1", SettledAt: t3},
			domain.DecideRecordProviderSettlement,
		).ThenErrorIs(domain.ErrInvalidTransferState)
	})

	t.Run("failure idempotent and rejects settled or cancelled", func(t *testing.T) {
		testTransferSpec(t).Given(initEv).When(
			tid.String(),
			domain.RecordProviderFailure{TransferID: tid, Reason: "insufficient funds", FailedAt: t2},
			domain.DecideRecordProviderFailure,
		).Then(failEv)

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.RecordProviderFailure{TransferID: tid, Reason: "insufficient funds", FailedAt: t2},
			domain.DecideRecordProviderFailure,
		).Then(failEv)

		testTransferSpec(t).Given(initEv, failEv).When(
			tid.String(),
			domain.RecordProviderFailure{TransferID: tid, Reason: "insufficient funds", FailedAt: t3},
			domain.DecideRecordProviderFailure,
		).ThenNoEvents()

		testTransferSpec(t).Given(initEv, setEv).When(
			tid.String(),
			domain.RecordProviderFailure{TransferID: tid, Reason: "late failure", FailedAt: t3},
			domain.DecideRecordProviderFailure,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, cancelEv).When(
			tid.String(),
			domain.RecordProviderFailure{TransferID: tid, Reason: "after cancel", FailedAt: t3},
			domain.DecideRecordProviderFailure,
		).ThenErrorIs(domain.ErrInvalidTransferState)
	})

	t.Run("settlement notification requires settled status and is idempotent", func(t *testing.T) {
		notifEv := eventsv1.TransferNotificationDispatched{
			TransferID: tid, CustomerID: cid, NotificationKind: "transfer_settled", DispatchedAt: t3,
		}
		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.NotifyCustomerOfSettlement{TransferID: tid, DispatchedAt: t3},
			domain.DecideNotifyCustomerOfSettlement,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, subEv, setEv).When(
			tid.String(),
			domain.NotifyCustomerOfSettlement{TransferID: tid, DispatchedAt: t3},
			domain.DecideNotifyCustomerOfSettlement,
		).Then(notifEv)

		testTransferSpec(t).Given(initEv, subEv, setEv, notifEv).When(
			tid.String(),
			domain.NotifyCustomerOfSettlement{TransferID: tid, DispatchedAt: t4},
			domain.DecideNotifyCustomerOfSettlement,
		).ThenNoEvents()
	})

	t.Run("erasure requires terminal status and is idempotent", func(t *testing.T) {
		eraseEv := eventsv1.TransferBankingDetailsErased{TransferID: tid, ErasedAt: t4}
		testTransferSpec(t).Given(initEv).When(
			tid.String(),
			domain.EraseTransferBankingDetails{TransferID: tid, ErasedAt: t4},
			domain.DecideEraseTransferBankingDetails,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, subEv).When(
			tid.String(),
			domain.EraseTransferBankingDetails{TransferID: tid, ErasedAt: t4},
			domain.DecideEraseTransferBankingDetails,
		).ThenErrorIs(domain.ErrInvalidTransferState)

		testTransferSpec(t).Given(initEv, subEv, setEv).When(
			tid.String(),
			domain.EraseTransferBankingDetails{TransferID: tid, ErasedAt: t4},
			domain.DecideEraseTransferBankingDetails,
		).Then(eraseEv).ThenState(func(s domain.Transfer) {
			if !s.BankingDetailsErased || s.BeneficiaryAccountNumber != "" || s.BeneficiaryName != "" || s.BeneficiaryRoutingNumber != "" {
				t.Fatalf("expected erased state with zeroed banking fields, got %+v", s)
			}
		})

		testTransferSpec(t).Given(initEv, subEv, setEv, eraseEv).When(
			tid.String(),
			domain.EraseTransferBankingDetails{TransferID: tid, ErasedAt: t4},
			domain.DecideEraseTransferBankingDetails,
		).ThenNoEvents()

		testTransferSpec(t).Given(initEv, failEv).When(
			tid.String(),
			domain.EraseTransferBankingDetails{TransferID: tid, ErasedAt: t4},
			domain.DecideEraseTransferBankingDetails,
		).Then(eraseEv)

		testTransferSpec(t).Given(initEv, cancelEv).When(
			tid.String(),
			domain.EraseTransferBankingDetails{TransferID: tid, ErasedAt: t4},
			domain.DecideEraseTransferBankingDetails,
		).Then(eraseEv)
	})
}
