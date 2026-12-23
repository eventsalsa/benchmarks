package domain

import "time"

// RecordPaymentProviderWebhook is the domain command applying a provider callback.
type RecordPaymentProviderWebhook struct {
	TransferID        string
	ProviderEventID   string
	Status            ProviderStatus
	ProviderReference string
	FailureCode       string
	OccurredAt        time.Time
}
