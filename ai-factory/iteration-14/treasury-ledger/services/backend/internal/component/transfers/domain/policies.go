package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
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

// PlanPaymentSubmission maps TransferInitiated into a PaymentProvider submission request.
func PlanPaymentSubmission(ev eventsv1.TransferInitiated) PaymentSubmissionRequest {
	return PaymentSubmissionRequest{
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
