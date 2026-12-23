package v1

import "time"

// TransferCreated is emitted when a customer creates a pending transfer.
type TransferCreated struct {
	TransferID               string    `json:"transfer_id"`
	CustomerID               string    `json:"customer_id"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	SourceAccountHolder      string    `json:"source_account_holder"`
	SourceAccountNumber      string    `json:"source_account_number"`
	SourceBankCode           string    `json:"source_bank_code"`
	DestinationAccountHolder string    `json:"destination_account_holder"`
	DestinationAccountNumber string    `json:"destination_account_number"`
	DestinationBankCode      string    `json:"destination_bank_code"`
	CreatedAt                time.Time `json:"created_at"`
}
