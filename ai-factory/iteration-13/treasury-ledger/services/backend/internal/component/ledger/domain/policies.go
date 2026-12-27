package domain

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// SettledTransferNotice is the translated local notice produced by the
// Ledger Settlement Inbound ACL from transfers.integration.transfer_settled.v1.
type SettledTransferNotice struct {
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderRef          string
	SettledAt            time.Time
}

// ReversedTransferNotice is the translated local notice produced by the
// Ledger Reversal Inbound ACL from transfers.integration.transfer_reversed.v1.
type ReversedTransferNotice struct {
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountMinor          int64
	Currency             string
	ProviderRef          string
	ReversedBy           string
	Reason               string
	ReversedAt           time.Time
}

// CustomerNotificationRequest carries the notification payload planned by
// CustomerNotificationPolicy after a settlement or reversal journal entry is posted.
type CustomerNotificationRequest struct {
	JournalEntryID  string
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	ProviderRef     string
	EntryType       string
	ReversedBy      string
	Reason          string
	PostedAt        time.Time
}

// ReversalStreamID derives a deterministic UUID (distinct from transferID) for
// the reversing JournalEntry aggregate stream so original settlement streams
// remain immutable and duplicate reversal deliveries are idempotent no-ops.
func ReversalStreamID(transferID string) string {
	sum := sha256.Sum256([]byte("treasury-ledger:reversal:" + strings.TrimSpace(transferID)))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x50 // version 5 marker
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// PlanPostJournalEntry maps a settled transfer notice to a PostJournalEntry command.
// The JournalEntry stream ID is deterministic (keyed by TransferID) so duplicate
// deliveries result in an idempotent no-op.
func PlanPostJournalEntry(notice SettledTransferNotice, debitRef, creditRef AccountRef, postedAt time.Time) PostJournalEntry {
	return PostJournalEntry{
		JournalEntryID:  notice.TransferID,
		TransferID:      notice.TransferID,
		DebitAccountID:  notice.SourceAccountID,
		CreditAccountID: notice.DestinationAccountID,
		AmountMinor:     notice.AmountMinor,
		Currency:        notice.Currency,
		ProviderRef:     notice.ProviderRef,
		PostedAt:        postedAt,
		DebitAccount:    debitRef,
		CreditAccount:   creditRef,
	}
}

// PlanPostReversalJournalEntry maps a reversed transfer notice to a
// PostReversalJournalEntry command with swapped debit/credit accounts and a
// distinct deterministic reversal stream identity derived from TransferID.
func PlanPostReversalJournalEntry(notice ReversedTransferNotice, debitRef, creditRef AccountRef, postedAt time.Time) PostReversalJournalEntry {
	return PostReversalJournalEntry{
		JournalEntryID:  ReversalStreamID(notice.TransferID),
		TransferID:      notice.TransferID,
		DebitAccountID:  notice.DestinationAccountID,
		CreditAccountID: notice.SourceAccountID,
		AmountMinor:     notice.AmountMinor,
		Currency:        notice.Currency,
		ProviderRef:     notice.ProviderRef,
		ReversedBy:      notice.ReversedBy,
		Reason:          notice.Reason,
		PostedAt:        postedAt,
		DebitAccount:    debitRef,
		CreditAccount:   creditRef,
	}
}

// PlanCustomerNotification maps a JournalEntryPosted event to an outbound notification request.
func PlanCustomerNotification(ev eventsv1.JournalEntryPosted) CustomerNotificationRequest {
	return CustomerNotificationRequest{
		JournalEntryID:  ev.JournalEntryID,
		TransferID:      ev.TransferID,
		DebitAccountID:  ev.DebitAccountID,
		CreditAccountID: ev.CreditAccountID,
		AmountMinor:     ev.AmountMinor,
		Currency:        ev.Currency,
		ProviderRef:     ev.ProviderRef,
		EntryType:       EntryTypeSettlement,
		PostedAt:        ev.PostedAt,
	}
}

// PlanReversalCustomerNotification maps a ReversalJournalEntryPosted event to
// an outbound notification request.
func PlanReversalCustomerNotification(ev eventsv1.ReversalJournalEntryPosted) CustomerNotificationRequest {
	return CustomerNotificationRequest{
		JournalEntryID:  ev.JournalEntryID,
		TransferID:      ev.TransferID,
		DebitAccountID:  ev.DebitAccountID,
		CreditAccountID: ev.CreditAccountID,
		AmountMinor:     ev.AmountMinor,
		Currency:        ev.Currency,
		ProviderRef:     ev.ProviderRef,
		EntryType:       EntryTypeReversal,
		ReversedBy:      ev.ReversedBy,
		Reason:          ev.Reason,
		PostedAt:        ev.PostedAt,
	}
}
