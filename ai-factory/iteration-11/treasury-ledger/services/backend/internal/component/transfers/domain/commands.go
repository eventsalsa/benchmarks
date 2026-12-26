package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// InitiateTransfer requests creation of a new outbound treasury transfer.
type InitiateTransfer struct {
	TransferID           uuid.UUID
	SourceAccountID      uuid.UUID
	DestinationAccountID uuid.UUID
	AmountCents          int64
	Currency             string
	AccountNumber        string
	RoutingNumber        string
	IdempotencyKey       string
	InitiatedAt          time.Time
}

// RecordSettlementCallback applies a payment-provider settlement or failure callback.
type RecordSettlementCallback struct {
	TransferID        uuid.UUID
	ProviderReference string
	Outcome           string // "SETTLED" or "FAILED"
	Reason            string
	OccurredAt        time.Time
}

// DecideInitiate validates and emits TransferInitiated (or noop on duplicate idempotency key).
func DecideInitiate(state Transfer, cmd InitiateTransfer) ([]any, error) {
	if cmd.TransferID == uuid.Nil() {
		return nil, ErrInvalidTransferID
	}
	if state.Status != StatusNone {
		if state.IdempotencyKey == cmd.IdempotencyKey && cmd.IdempotencyKey != "" {
			return nil, nil
		}
		return nil, ErrInvalidTransferID
	}
	if cmd.AmountCents <= 0 {
		return nil, ErrInvalidAmount
	}
	if cmd.SourceAccountID == uuid.Nil() || cmd.DestinationAccountID == uuid.Nil() || cmd.SourceAccountID == cmd.DestinationAccountID {
		return nil, ErrSameAccount
	}
	if cmd.Currency != "USD" && cmd.Currency != "EUR" {
		return nil, ErrUnsupportedCurrency
	}
	acct := strings.TrimSpace(cmd.AccountNumber)
	rout := strings.TrimSpace(cmd.RoutingNumber)
	if !isASCIIAlnumLen(acct, 6, 34) || !isASCIIAlnumLen(rout, 6, 11) {
		return nil, ErrInvalidBankingDetails
	}
	if strings.TrimSpace(cmd.IdempotencyKey) == "" {
		return nil, ErrInvalidBankingDetails
	}
	return []any{
		eventsv1.TransferInitiated{
			TransferID:           cmd.TransferID,
			SourceAccountID:      cmd.SourceAccountID,
			DestinationAccountID: cmd.DestinationAccountID,
			AmountCents:          cmd.AmountCents,
			Currency:             cmd.Currency,
			AccountNumber:        acct,
			RoutingNumber:        rout,
			IdempotencyKey:       strings.TrimSpace(cmd.IdempotencyKey),
			InitiatedAt:          cmd.InitiatedAt.UTC(),
		},
	}, nil
}

// DecideRecordSettlement validates and emits TransferSettled or TransferFailed.
func DecideRecordSettlement(state Transfer, cmd RecordSettlementCallback) ([]any, error) {
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	if state.Status == StatusFailed {
		return nil, ErrTransferAlreadyFailed
	}
	if state.Status == StatusSettled {
		return nil, nil
	}

	outcome := strings.ToUpper(strings.TrimSpace(cmd.Outcome))
	switch outcome {
	case "SETTLED":
		return []any{
			eventsv1.TransferSettled{
				TransferID:           state.ID,
				SourceAccountID:      state.SourceAccountID,
				DestinationAccountID: state.DestinationAccountID,
				AmountCents:          state.AmountCents,
				Currency:             state.Currency,
				ProviderReference:    strings.TrimSpace(cmd.ProviderReference),
				SettledAt:            cmd.OccurredAt.UTC(),
			},
		}, nil
	case "FAILED":
		reason := strings.TrimSpace(cmd.Reason)
		if reason == "" {
			reason = "provider settlement failed"
		}
		return []any{
			eventsv1.TransferFailed{
				TransferID:        state.ID,
				ProviderReference: strings.TrimSpace(cmd.ProviderReference),
				Reason:            reason,
				FailedAt:          cmd.OccurredAt.UTC(),
			},
		}, nil
	default:
		return nil, ErrInvalidCallbackOutcome
	}
}

func isASCIIAlnumLen(s string, minLen, maxLen int) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}
