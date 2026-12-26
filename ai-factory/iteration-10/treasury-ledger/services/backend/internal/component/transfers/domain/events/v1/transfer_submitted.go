package v1

import (
	"time"
	"uuid"
)

type TransferSubmitted struct {
	TransferID        uuid.UUID `json:"transfer_id"`
	ProviderReference string    `json:"provider_reference"`
	SubmittedAt       time.Time `json:"submitted_at"`
}
