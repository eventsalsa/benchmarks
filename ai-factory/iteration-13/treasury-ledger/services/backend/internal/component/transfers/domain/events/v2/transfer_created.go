package v2

import "time"

// TransferCreated (v2) adds RequiresApproval to support dual-control approval
// on high-value transfers. Historical v1 events upcast with RequiresApproval = false.
// BeneficiaryAccountNumber and BeneficiaryRoutingNumber are encrypted at rest
// in the persistence layer (@encrypt(rotatable)).
type TransferCreated struct {
	TransferID               string    `json:"transfer_id"`
	SourceAccountID          string    `json:"source_account_id"`
	DestinationAccountID     string    `json:"destination_account_id"`
	BeneficiaryName          string    `json:"beneficiary_name"`
	BeneficiaryAccountNumber string    `json:"beneficiary_account_number"`
	BeneficiaryRoutingNumber string    `json:"beneficiary_routing_number"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	Reference                *string   `json:"reference,omitempty"`
	IdempotencyKey           string    `json:"idempotency_key"`
	CreatedBy                string    `json:"created_by"`
	CreatedAt                time.Time `json:"created_at"`
	RequiresApproval         bool      `json:"requires_approval"`
}
