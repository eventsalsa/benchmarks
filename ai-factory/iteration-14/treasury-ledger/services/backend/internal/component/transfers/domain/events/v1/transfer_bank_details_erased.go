package v1

import "time"

// TransferBankDetailsErased records irreversible crypto-shredding of bank details.
type TransferBankDetailsErased struct {
	TransferID string    `json:"transfer_id"`
	ErasedBy   string    `json:"erased_by"`
	ErasedAt   time.Time `json:"erased_at"`
}
