package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"

	"example.com/treasury-ledger/internal/component/transfers/domain"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	commands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
)

// RecordProviderWebhookHandler adapts provider webhooks to the domain command handler.
type RecordProviderWebhookHandler struct {
	domain command.Handler[domain.RecordPaymentProviderWebhook]
}

// Handle implements command.Handler.
func (h *RecordProviderWebhookHandler) Handle(ctx context.Context, cmd commands.RecordPaymentProviderWebhook) error {
	status, ok := providerStatus(cmd.Status)
	if !ok {
		return transferspublic.ErrInvalidProviderStatus
	}
	err := h.domain.Handle(ctx, domain.RecordPaymentProviderWebhook{
		TransferID:        cmd.TransferID,
		ProviderEventID:   cmd.ProviderEventID,
		Status:            status,
		ProviderReference: cmd.ProviderReference,
		FailureCode:       cmd.FailureCode,
		OccurredAt:        cmd.OccurredAt,
	})
	return MapError(err)
}

func providerStatus(value string) (domain.ProviderStatus, bool) {
	switch domain.ProviderStatus(value) {
	case domain.ProviderStatusProcessing:
		return domain.ProviderStatusProcessing, true
	case domain.ProviderStatusSettled:
		return domain.ProviderStatusSettled, true
	case domain.ProviderStatusFailed:
		return domain.ProviderStatusFailed, true
	default:
		return "", false
	}
}
