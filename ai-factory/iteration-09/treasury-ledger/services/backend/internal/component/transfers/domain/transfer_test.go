package domain_test

import (
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/treasury-ledger/internal/component/transfers/domain"
	eventsv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
)

func TestTransferRules(t *testing.T) {
	spec := spectest.For(t, domain.InitialTransfer, domain.EvolveTransfer)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	validCreate := func() domain.CreateTransfer {
		return domain.CreateTransfer{
			TransferID:               "transfer-1",
			CustomerID:               "customer-1",
			AmountMinor:              12500,
			Currency:                 "USD",
			SourceAccountHolder:      " Alice ",
			SourceAccountNumber:      "000123456789",
			SourceBankCode:           "021000021",
			DestinationAccountHolder: " Bob ",
			DestinationAccountNumber: "987654321000",
			DestinationBankCode:      "021000021",
			CreatedAt:                now,
		}
	}

	t.Run("rule 1-3 create pending transfer", func(t *testing.T) {
		spec.When("transfer-1", validCreate(), domain.DecideCreateTransfer).
			Then(eventsv1.TransferCreated{
				TransferID:               "transfer-1",
				CustomerID:               "customer-1",
				AmountMinor:              12500,
				Currency:                 "USD",
				SourceAccountHolder:      "Alice",
				SourceAccountNumber:      "000123456789",
				SourceBankCode:           "021000021",
				DestinationAccountHolder: "Bob",
				DestinationAccountNumber: "987654321000",
				DestinationBankCode:      "021000021",
				CreatedAt:                now,
			}).
			ThenState(func(state domain.Transfer) {
				if state.Status != domain.StatusPending {
					t.Fatalf("status = %q, want pending", state.Status)
				}
				if state.Version != 1 {
					t.Fatalf("version = %d, want 1", state.Version)
				}
			})
	})

	t.Run("rule 1 create rejects non-positive amount", func(t *testing.T) {
		cmd := validCreate()
		cmd.AmountMinor = 0
		spec.When("transfer-1", cmd, domain.DecideCreateTransfer).ThenErrorIs(domain.ErrInvalidAmount)
	})

	t.Run("rule 1 create rejects invalid currency", func(t *testing.T) {
		cmd := validCreate()
		cmd.Currency = "usd"
		spec.When("transfer-1", cmd, domain.DecideCreateTransfer).ThenErrorIs(domain.ErrInvalidCurrency)
	})

	t.Run("rule 18 create accepts exact banking detail limits", func(t *testing.T) {
		cmd := validCreate()
		cmd.SourceAccountHolder = strings.Repeat("a", 200)
		cmd.SourceAccountNumber = strings.Repeat("1", 64)
		cmd.SourceBankCode = strings.Repeat("9", 32)
		cmd.DestinationAccountHolder = strings.Repeat("b", 200)
		cmd.DestinationAccountNumber = strings.Repeat("2", 64)
		cmd.DestinationBankCode = strings.Repeat("8", 32)
		spec.When("transfer-1", cmd, domain.DecideCreateTransfer).Then(eventsv1.TransferCreated{
			TransferID:               cmd.TransferID,
			CustomerID:               cmd.CustomerID,
			AmountMinor:              cmd.AmountMinor,
			Currency:                 cmd.Currency,
			SourceAccountHolder:      cmd.SourceAccountHolder,
			SourceAccountNumber:      cmd.SourceAccountNumber,
			SourceBankCode:           cmd.SourceBankCode,
			DestinationAccountHolder: cmd.DestinationAccountHolder,
			DestinationAccountNumber: cmd.DestinationAccountNumber,
			DestinationBankCode:      cmd.DestinationBankCode,
			CreatedAt:                cmd.CreatedAt,
		})
	})

	t.Run("rule 18 create rejects an invalid value in each of the six banking fields", func(t *testing.T) {
		fields := []struct {
			name  string
			limit int
			set   func(*domain.CreateTransfer, string)
		}{
			{name: "source account holder", limit: 200, set: func(c *domain.CreateTransfer, v string) { c.SourceAccountHolder = v }},
			{name: "source account number", limit: 64, set: func(c *domain.CreateTransfer, v string) { c.SourceAccountNumber = v }},
			{name: "source bank code", limit: 32, set: func(c *domain.CreateTransfer, v string) { c.SourceBankCode = v }},
			{name: "destination account holder", limit: 200, set: func(c *domain.CreateTransfer, v string) { c.DestinationAccountHolder = v }},
			{name: "destination account number", limit: 64, set: func(c *domain.CreateTransfer, v string) { c.DestinationAccountNumber = v }},
			{name: "destination bank code", limit: 32, set: func(c *domain.CreateTransfer, v string) { c.DestinationBankCode = v }},
		}
		for _, field := range fields {
			for _, invalid := range []struct {
				value string
				kind  string
			}{
				{value: "", kind: "missing"},
				{value: "   ", kind: "whitespace"},
				{value: strings.Repeat("x", field.limit+1), kind: "oversized"},
			} {
				cmd := validCreate()
				field.set(&cmd, invalid.value)
				spec.When("transfer-1", cmd, domain.DecideCreateTransfer).ThenErrorIs(domain.ErrInvalidAccountDetails)
			}
		}
	})

	created := eventsv1.TransferCreated{
		TransferID:               "transfer-1",
		CustomerID:               "customer-1",
		AmountMinor:              12500,
		Currency:                 "USD",
		SourceAccountHolder:      "Alice",
		SourceAccountNumber:      "000123456789",
		SourceBankCode:           "021000021",
		DestinationAccountHolder: "Bob",
		DestinationAccountNumber: "987654321000",
		DestinationBankCode:      "021000021",
		CreatedAt:                now,
	}

	t.Run("rule 4 processing callback transitions pending to processing", func(t *testing.T) {
		cmd := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-1",
			Status:            domain.ProviderStatusProcessing,
			ProviderReference: "ref-1",
			OccurredAt:        now.Add(time.Minute),
		}
		spec.Given(created).When("transfer-1", cmd, domain.DecideRecordPaymentProviderWebhook).
			Then(eventsv1.TransferProcessing{
				TransferID:        "transfer-1",
				CustomerID:        "customer-1",
				AmountMinor:       12500,
				Currency:          "USD",
				ProviderReference: "ref-1",
				ProviderEventID:   "evt-1",
				OccurredAt:        now.Add(time.Minute),
			}).
			ThenState(func(state domain.Transfer) {
				if state.Status != domain.StatusProcessing {
					t.Fatalf("status = %q, want processing", state.Status)
				}
			})
	})

	t.Run("rule 5 settled callback transitions pending to settled", func(t *testing.T) {
		cmd := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-2",
			Status:            domain.ProviderStatusSettled,
			ProviderReference: "ref-2",
			OccurredAt:        now.Add(2 * time.Minute),
		}
		spec.Given(created).When("transfer-1", cmd, domain.DecideRecordPaymentProviderWebhook).
			Then(eventsv1.TransferSettled{
				TransferID:        "transfer-1",
				CustomerID:        "customer-1",
				AmountMinor:       12500,
				Currency:          "USD",
				ProviderReference: "ref-2",
				ProviderEventID:   "evt-2",
				SettledAt:         now.Add(2 * time.Minute),
			}).
			ThenState(func(state domain.Transfer) {
				if state.Status != domain.StatusSettled {
					t.Fatalf("status = %q, want settled", state.Status)
				}
			})
	})

	t.Run("rule 6 failed callback transitions pending to failed", func(t *testing.T) {
		cmd := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-3",
			Status:            domain.ProviderStatusFailed,
			ProviderReference: "ref-3",
			FailureCode:       "insufficient_funds",
			OccurredAt:        now.Add(3 * time.Minute),
		}
		spec.Given(created).When("transfer-1", cmd, domain.DecideRecordPaymentProviderWebhook).
			Then(eventsv1.TransferFailed{
				TransferID:        "transfer-1",
				CustomerID:        "customer-1",
				AmountMinor:       12500,
				Currency:          "USD",
				ProviderReference: "ref-3",
				FailureCode:       "insufficient_funds",
				ProviderEventID:   "evt-3",
				FailedAt:          now.Add(3 * time.Minute),
			})
	})

	processing := eventsv1.TransferProcessing{
		TransferID:        "transfer-1",
		CustomerID:        "customer-1",
		AmountMinor:       12500,
		Currency:          "USD",
		ProviderReference: "ref-1",
		ProviderEventID:   "evt-1",
		OccurredAt:        now.Add(time.Minute),
	}
	settled := eventsv1.TransferSettled{
		TransferID:        "transfer-1",
		CustomerID:        "customer-1",
		AmountMinor:       12500,
		Currency:          "USD",
		ProviderReference: "ref-2",
		ProviderEventID:   "evt-2",
		SettledAt:         now.Add(2 * time.Minute),
	}
	failed := eventsv1.TransferFailed{
		TransferID:        "transfer-1",
		CustomerID:        "customer-1",
		AmountMinor:       12500,
		Currency:          "USD",
		ProviderReference: "ref-3",
		FailureCode:       "insufficient_funds",
		ProviderEventID:   "evt-3",
		FailedAt:          now.Add(3 * time.Minute),
	}

	t.Run("rule 5 processing can settle", func(t *testing.T) {
		cmd := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-2",
			Status:            domain.ProviderStatusSettled,
			ProviderReference: "ref-2",
			OccurredAt:        now.Add(2 * time.Minute),
		}
		spec.Given(created, processing).When("transfer-1", cmd, domain.DecideRecordPaymentProviderWebhook).Then(settled)
	})

	t.Run("rule 6 processing can fail", func(t *testing.T) {
		cmd := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-3",
			Status:            domain.ProviderStatusFailed,
			ProviderReference: "ref-3",
			FailureCode:       "insufficient_funds",
			OccurredAt:        now.Add(3 * time.Minute),
		}
		spec.Given(created, processing).When("transfer-1", cmd, domain.DecideRecordPaymentProviderWebhook).Then(failed)
	})

	t.Run("rule 8-9 duplicate stale and conflicting callbacks are no-ops", func(t *testing.T) {
		duplicateProcessing := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-1b",
			Status:            domain.ProviderStatusProcessing,
			ProviderReference: "ref-1",
			OccurredAt:        now.Add(4 * time.Minute),
		}
		spec.Given(created, processing).When("transfer-1", duplicateProcessing, domain.DecideRecordPaymentProviderWebhook).ThenNoEvents()

		lateProcessing := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-late",
			Status:            domain.ProviderStatusProcessing,
			ProviderReference: "ref-2",
			OccurredAt:        now.Add(5 * time.Minute),
		}
		spec.Given(created, settled).When("transfer-1", lateProcessing, domain.DecideRecordPaymentProviderWebhook).ThenNoEvents()

		conflictingFailed := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-conflict",
			Status:            domain.ProviderStatusFailed,
			ProviderReference: "ref-2",
			FailureCode:       "late_failure",
			OccurredAt:        now.Add(6 * time.Minute),
		}
		spec.Given(created, settled).When("transfer-1", conflictingFailed, domain.DecideRecordPaymentProviderWebhook).ThenNoEvents()
		spec.Given(created, failed).When("transfer-1", conflictingFailed, domain.DecideRecordPaymentProviderWebhook).ThenNoEvents()

		conflictingSettled := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-conflict-2",
			Status:            domain.ProviderStatusSettled,
			ProviderReference: "ref-3",
			OccurredAt:        now.Add(7 * time.Minute),
		}
		spec.Given(created, failed).When("transfer-1", conflictingSettled, domain.DecideRecordPaymentProviderWebhook).ThenNoEvents()
	})

	t.Run("rule 7 provider callback validation", func(t *testing.T) {
		missingRef := domain.RecordPaymentProviderWebhook{
			TransferID:      "transfer-1",
			ProviderEventID: "evt-4",
			Status:          domain.ProviderStatusSettled,
			OccurredAt:      now,
		}
		spec.Given(created).When("transfer-1", missingRef, domain.DecideRecordPaymentProviderWebhook).ThenErrorIs(domain.ErrProviderReferenceMissing)

		missingFailure := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-5",
			Status:            domain.ProviderStatusFailed,
			ProviderReference: "ref-5",
			OccurredAt:        now,
		}
		spec.Given(created).When("transfer-1", missingFailure, domain.DecideRecordPaymentProviderWebhook).ThenErrorIs(domain.ErrFailureCodeMissing)

	})

	t.Run("rule 21 unsupported provider status rejected", func(t *testing.T) {
		unsupported := domain.RecordPaymentProviderWebhook{
			TransferID:        "transfer-1",
			ProviderEventID:   "evt-6",
			Status:            domain.ProviderStatus("unknown"),
			ProviderReference: "ref-6",
			OccurredAt:        now,
		}
		spec.Given(created).When("transfer-1", unsupported, domain.DecideRecordPaymentProviderWebhook).ThenErrorIs(domain.ErrInvalidProviderStatus)
		spec.Given(created, settled).When("transfer-1", unsupported, domain.DecideRecordPaymentProviderWebhook).ThenErrorIs(domain.ErrInvalidProviderStatus)
		spec.Given(created, failed).When("transfer-1", unsupported, domain.DecideRecordPaymentProviderWebhook).ThenErrorIs(domain.ErrInvalidProviderStatus)
	})

	t.Run("rule 17 unknown transfer callback rejected", func(t *testing.T) {
		cmd := domain.RecordPaymentProviderWebhook{
			TransferID:        "missing",
			ProviderEventID:   "evt-7",
			Status:            domain.ProviderStatusSettled,
			ProviderReference: "ref-7",
			OccurredAt:        now,
		}
		spec.When("missing", cmd, domain.DecideRecordPaymentProviderWebhook).ThenErrorIs(domain.ErrTransferNotFound)
	})

	t.Run("rule 20 create rejects existing transfer", func(t *testing.T) {
		spec.Given(created).When("transfer-1", validCreate(), domain.DecideCreateTransfer).ThenErrorIs(domain.ErrTransferAlreadyExists)
	})
}
