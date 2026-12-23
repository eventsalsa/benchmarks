package v1

import "time"

// RecordPaymentProviderWebhook applies a verified provider webhook event.
type RecordPaymentProviderWebhook struct {
	TransferID        string
	ProviderEventID   string
	Status            string
	ProviderReference string
	FailureCode       string
	OccurredAt        time.Time
}
