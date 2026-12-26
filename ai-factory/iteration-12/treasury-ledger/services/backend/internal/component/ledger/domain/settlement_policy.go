package domain

import "time"

// TransferSettledNotice is the local domain notice translated from the
// transfers.integration.transfer_settled.v1 contract at the Inbound ACL.
type TransferSettledNotice struct {
	TransferID           string
	SourceAccountID      string
	DestinationAccountID string
	AmountCents          int64
	Currency             string
	SettledAt            time.Time
}

// ApplySettlementPolicy translates a settled transfer notice into the internal
// PostTransferEntry command using TransferID as the deterministic entry ID.
func ApplySettlementPolicy(notice TransferSettledNotice) PostTransferEntry {
	return PostTransferEntry{
		EntryID:              notice.TransferID,
		TransferID:           notice.TransferID,
		SourceAccountID:      notice.SourceAccountID,
		DestinationAccountID: notice.DestinationAccountID,
		AmountCents:          notice.AmountCents,
		Currency:             notice.Currency,
		PostedAt:             notice.SettledAt.UTC(),
	}
}
