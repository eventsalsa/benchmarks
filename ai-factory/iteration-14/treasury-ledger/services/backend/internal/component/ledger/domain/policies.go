package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// transferEntryNamespace is a fixed RFC 4122 namespace UUID for deterministic
// transfer-settlement and transfer-reversal JournalEntry IDs derived from transfer_id.
var transferEntryNamespace = [16]byte{
	0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1,
	0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8,
}

// TransferSettledNotice is the translated local notice from transfers.integration.transfer_settled.v1.
type TransferSettledNotice struct {
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderRef          string
	SettledAt            time.Time
}

// TransferReversedNotice is the translated local notice from transfers.integration.transfer_reversed.v1.
type TransferReversedNotice struct {
	TransferID             string
	OriginalJournalEntryID string
	SourceAccountID        string
	DestinationAccountID   string
	AmountMinor            int64
	Currency               string
	ReversedBy             string
	Reason                 string
	ReversedAt             time.Time
}

// DeterministicEntryIDForTransfer returns the idempotent JournalEntry UUID for a transfer_id.
func DeterministicEntryIDForTransfer(transferID string) string {
	return shared.DeterministicUUIDv5(transferEntryNamespace, "treasury-ledger:transfer:"+strings.TrimSpace(transferID))
}

// DeterministicReversalEntryIDForTransfer returns the idempotent reversing JournalEntry UUID for a transfer_id.
func DeterministicReversalEntryIDForTransfer(transferID string) string {
	return shared.DeterministicUUIDv5(transferEntryNamespace, "reversal:"+strings.TrimSpace(transferID))
}

// PlanJournalPosting maps a TransferSettledNotice into a balanced PostJournalEntry command.
// Debits destination_account_id and credits source_account_id per Rule 10.
func PlanJournalPosting(notice TransferSettledNotice) PostJournalEntry {
	transferID := strings.TrimSpace(notice.TransferID)
	currency := strings.TrimSpace(notice.Currency)
	return PostJournalEntry{
		EntryID:          DeterministicEntryIDForTransfer(transferID),
		SourceTransferID: transferID,
		EntryType:        EntryTypeSettlement,
		IdempotencyKey:   "transfer:" + transferID,
		Currency:         currency,
		Description:      fmt.Sprintf("Settlement posting for transfer %s (ref %s)", transferID, strings.TrimSpace(notice.ProviderRef)),
		PostedBy:         "policy:JournalPostingPolicy",
		PostedAt:         notice.SettledAt.UTC(),
		Lines: []JournalLineInput{
			{
				AccountID:   strings.TrimSpace(notice.DestinationAccountID),
				Direction:   DirectionDebit,
				AmountMinor: notice.AmountMinor,
				Currency:    currency,
			},
			{
				AccountID:   strings.TrimSpace(notice.SourceAccountID),
				Direction:   DirectionCredit,
				AmountMinor: notice.AmountMinor,
				Currency:    currency,
			},
		},
	}
}

// PlanReversalPosting maps a TransferReversedNotice into a balanced reversing PostJournalEntry command.
// Swaps debit and credit legs (debits source_account_id, credits destination_account_id) per Rule 11.
func PlanReversalPosting(notice TransferReversedNotice) PostJournalEntry {
	transferID := strings.TrimSpace(notice.TransferID)
	currency := strings.TrimSpace(notice.Currency)
	origID := strings.TrimSpace(notice.OriginalJournalEntryID)
	return PostJournalEntry{
		EntryID:          DeterministicReversalEntryIDForTransfer(transferID),
		SourceTransferID: transferID,
		EntryType:        EntryTypeReversal,
		ReversesEntryID:  origID,
		IdempotencyKey:   "transfer-reversal:" + transferID,
		Currency:         currency,
		Description:      fmt.Sprintf("Reversal posting for transfer %s (reverses %s): %s", transferID, origID, strings.TrimSpace(notice.Reason)),
		PostedBy:         "policy:ReversalPostingPolicy",
		PostedAt:         notice.ReversedAt.UTC(),
		Lines: []JournalLineInput{
			{
				AccountID:   strings.TrimSpace(notice.SourceAccountID),
				Direction:   DirectionDebit,
				AmountMinor: notice.AmountMinor,
				Currency:    currency,
			},
			{
				AccountID:   strings.TrimSpace(notice.DestinationAccountID),
				Direction:   DirectionCredit,
				AmountMinor: notice.AmountMinor,
				Currency:    currency,
			},
		},
	}
}
