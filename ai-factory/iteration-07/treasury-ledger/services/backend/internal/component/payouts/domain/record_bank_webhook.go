package domain

import (
	"fmt"
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

const (
	WebhookStatusSettled  = "settled"
	WebhookStatusDeferred = "deferred"
	WebhookStatusFailed   = "failed"
)

// RecordBankWebhook is the domain command to record a verified bank webhook.
type RecordBankWebhook struct {
	PayoutID      string
	WebhookID     string
	Status        string
	BankReference string
	Reason        string
}

// DecideRecordBankWebhook validates and decides the events emitted by RecordBankWebhook.
func DecideRecordBankWebhook(state Payout, cmd RecordBankWebhook) ([]Event, error) {
	if state.Status == StatusNone {
		return nil, fmt.Errorf("%w: payout %s", ErrPayoutNotFound, cmd.PayoutID)
	}
	if strings.TrimSpace(cmd.WebhookID) == "" {
		return nil, fmt.Errorf("%w: webhook id is required", ErrInvalidWebhook)
	}
	if _, duplicate := state.WebhookIDs[cmd.WebhookID]; duplicate {
		return nil, nil
	}

	switch cmd.Status {
	case WebhookStatusSettled:
		if strings.TrimSpace(cmd.BankReference) == "" {
			return nil, fmt.Errorf("%w: settled webhook requires bank_reference", ErrInvalidWebhook)
		}
	case WebhookStatusDeferred:
		if strings.TrimSpace(cmd.Reason) == "" {
			return nil, fmt.Errorf("%w: deferred webhook requires reason", ErrInvalidWebhook)
		}
	case WebhookStatusFailed:
		if strings.TrimSpace(cmd.Reason) == "" {
			return nil, fmt.Errorf("%w: failed webhook requires reason", ErrInvalidWebhook)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported status %q", ErrInvalidWebhook, cmd.Status)
	}

	if state.Status == StatusSettled {
		return nil, fmt.Errorf("%w: payout %s", ErrPayoutAlreadySettled, cmd.PayoutID)
	}

	switch cmd.Status {
	case WebhookStatusSettled:
		return []Event{eventsv1.PayoutSettled{
			PayoutID:      state.PayoutID,
			ExpenseID:     state.ExpenseID,
			BankReference: cmd.BankReference,
			WebhookID:     cmd.WebhookID,
		}}, nil
	case WebhookStatusDeferred:
		return []Event{eventsv1.PayoutDeferred{
			PayoutID:  state.PayoutID,
			ExpenseID: state.ExpenseID,
			Reason:    cmd.Reason,
			WebhookID: cmd.WebhookID,
		}}, nil
	default:
		return []Event{eventsv1.PayoutFailed{
			PayoutID:  state.PayoutID,
			ExpenseID: state.ExpenseID,
			Reason:    cmd.Reason,
		}}, nil
	}
}
