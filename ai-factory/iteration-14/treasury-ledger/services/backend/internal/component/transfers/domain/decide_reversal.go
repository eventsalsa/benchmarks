package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideReverseTransfer initiates reversal of a completed settled transfer.
// Repeating ReverseTransfer on reversal_pending or reversed with the same reason returns noop;
// a different reason returns ErrReversalStateConflict.
func DecideReverseTransfer(state Transfer, cmd ReverseTransfer) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}

	reversedBy := strings.TrimSpace(cmd.ReversedBy)
	reason := strings.TrimSpace(cmd.Reason)
	if reversedBy == "" || reason == "" || cmd.ReversedAt.IsZero() {
		return nil, ErrInvalidReversalRequest
	}

	if state.Status == StatusReversalPending || state.Status == StatusReversed {
		if reason == state.ReversalReason {
			return nil, nil
		}
		return nil, ErrReversalStateConflict
	}

	if state.Status != StatusCompleted {
		return nil, ErrTransferNotReversible
	}

	return []any{
		eventsv1.TransferReversed{
			TransferID:             state.ID,
			OriginalJournalEntryID: state.JournalEntryID,
			SourceAccountID:        state.SourceAccountID,
			DestinationAccountID:   state.DestinationAccountID,
			AmountMinor:            state.AmountMinor,
			Currency:               state.Currency,
			ReversedBy:             reversedBy,
			Reason:                 reason,
			ReversedAt:             cmd.ReversedAt.UTC(),
		},
	}, nil
}

// DecideConfirmTransferReversal transitions a reversal_pending transfer to reversed after the
// reversing ledger counter-entry commits.
func DecideConfirmTransferReversal(state Transfer, cmd ConfirmTransferReversal) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}

	entryID := strings.TrimSpace(cmd.ReversalJournalEntryID)
	currency := strings.TrimSpace(cmd.Currency)
	if !shared.IsValidUUID(entryID) || cmd.AmountMinor <= 0 || !shared.IsValidCurrency(currency) || cmd.ConfirmedAt.IsZero() {
		return nil, ErrPostingMismatch
	}

	if state.Status == StatusReversed {
		if state.ReversalJournalEntryID == entryID &&
			state.AmountMinor == cmd.AmountMinor &&
			state.Currency == currency {
			return nil, nil
		}
		return nil, ErrPostingMismatch
	}
	if state.Status != StatusReversalPending {
		return nil, ErrTransferNotPendingReversal
	}
	if state.AmountMinor != cmd.AmountMinor || state.Currency != currency {
		return nil, ErrPostingMismatch
	}

	return []any{
		eventsv1.TransferReversalConfirmed{
			TransferID:             state.ID,
			ReversalJournalEntryID: entryID,
			AmountMinor:            state.AmountMinor,
			Currency:               state.Currency,
			ConfirmedAt:            cmd.ConfirmedAt.UTC(),
		},
	}, nil
}
