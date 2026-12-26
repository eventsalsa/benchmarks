package v1

import (
	"time"
	"uuid"
)

type TransferInitiated struct {
	TransferID               uuid.UUID `json:"transfer_id"`
	CustomerID               uuid.UUID `json:"customer_id"`
	SourceAccountID          string    `json:"source_account_id"`
	DestinationAccountID     string    `json:"destination_account_id"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	BeneficiaryName          string    `json:"beneficiary_name"`
	BeneficiaryAccountNumber string    `json:"beneficiary_account_number"`
	BeneficiaryRoutingNumber string    `json:"beneficiary_routing_number"`
	IdempotencyKey           string    `json:"idempotency_key"`
	InitiatedAt              time.Time `json:"initiated_at"`
}
