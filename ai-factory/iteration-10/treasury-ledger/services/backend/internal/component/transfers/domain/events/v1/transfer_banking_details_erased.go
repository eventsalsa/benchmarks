package v1

import (
	"time"
	"uuid"
)

type TransferBankingDetailsErased struct {
	TransferID uuid.UUID `json:"transfer_id"`
	ErasedAt   time.Time `json:"erased_at"`
}
