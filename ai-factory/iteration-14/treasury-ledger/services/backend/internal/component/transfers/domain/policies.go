package domain

import (
	"strings"
	"time"

	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

// PaymentSubmissionRequest is the pure domain intent sent to PaymentProvider.
type PaymentSubmissionRequest struct {
	TransferID               string
	SourceAccountID          string
	DestinationAccountID     string
	DestinationAccountNumber string
	DestinationRoutingNumber string
	AmountMinor              int64
	Currency                 string
	IdempotencyKey           string
}

// PlanPaymentSubmission maps TransferInitiated v2 into a PaymentProvider submission request
// when the transfer does not require dual-control approval. Returns nil when RequiresApproval is true.
func PlanPaymentSubmission(ev eventsv2.TransferInitiated) *PaymentSubmissionRequest {
	if ev.RequiresApproval {
		return nil
	}
	return &PaymentSubmissionRequest{
		TransferID:               ev.TransferID,
		SourceAccountID:          ev.SourceAccountID,
		DestinationAccountID:     ev.DestinationAccountID,
		DestinationAccountNumber: ev.DestinationAccountNumber,
		DestinationRoutingNumber: ev.DestinationRoutingNumber,
		AmountMinor:              ev.AmountMinor,
		Currency:                 ev.Currency,
		IdempotencyKey:           ev.IdempotencyKey,
	}
}

// PlanPaymentSubmissionFromTransfer builds a PaymentProvider submission request from
// reconstructed Transfer state (used after TransferApproved transitions a transfer to pending_settlement).
func PlanPaymentSubmissionFromTransfer(state Transfer) PaymentSubmissionRequest {
	return PaymentSubmissionRequest{
		TransferID:               state.ID,
		SourceAccountID:          state.SourceAccountID,
		DestinationAccountID:     state.DestinationAccountID,
		DestinationAccountNumber: state.DestinationAccountNumber,
		DestinationRoutingNumber: state.DestinationRoutingNumber,
		AmountMinor:              state.AmountMinor,
		Currency:                 state.Currency,
		IdempotencyKey:           state.IdempotencyKey,
	}
}

// JournalEntryPostedNotice is the translated local notice from ledger.integration.journal_entry_posted.v1.
type JournalEntryPostedNotice struct {
	EntryID          string
	SourceTransferID string
	Currency         string
	TotalMinor       int64
	PostedAt         time.Time
}

// PlanLedgerConfirmation returns a ConfirmLedgerPosting intent for transfer-linked postings,
// or nil when SourceTransferID is empty (manual unrelated postings).
func PlanLedgerConfirmation(notice JournalEntryPostedNotice) *ConfirmLedgerPosting {
	transferID := strings.TrimSpace(notice.SourceTransferID)
	if transferID == "" {
		return nil
	}
	return &ConfirmLedgerPosting{
		TransferID:     transferID,
		JournalEntryID: strings.TrimSpace(notice.EntryID),
		AmountMinor:    notice.TotalMinor,
		Currency:       strings.TrimSpace(notice.Currency),
		ConfirmedAt:    notice.PostedAt.UTC(),
	}
}

// JournalEntryPostedV2Notice is the translated local notice from ledger.integration.journal_entry_posted.v2.
type JournalEntryPostedV2Notice struct {
	EntryID          string
	SourceTransferID string
	EntryType        string
	ReversesEntryID  string
	Currency         string
	TotalMinor       int64
	PostedAt         time.Time
}

// PlanReversalConfirmation returns a ConfirmTransferReversal intent when EntryType is "reversal"
// and SourceTransferID is non-empty; otherwise returns nil so non-reversal/unlinked v2 events are ignored.
func PlanReversalConfirmation(notice JournalEntryPostedV2Notice) *ConfirmTransferReversal {
	if strings.TrimSpace(notice.EntryType) != "reversal" {
		return nil
	}
	transferID := strings.TrimSpace(notice.SourceTransferID)
	if transferID == "" {
		return nil
	}
	return &ConfirmTransferReversal{
		TransferID:             transferID,
		ReversalJournalEntryID: strings.TrimSpace(notice.EntryID),
		AmountMinor:            notice.TotalMinor,
		Currency:               strings.TrimSpace(notice.Currency),
		ConfirmedAt:            notice.PostedAt.UTC(),
	}
}
