package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"
	"uuid"

	transferscommands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// ReceivePaymentProviderWebhook implements POST /v1/webhooks/payment-provider.
func (h *Handler) ReceivePaymentProviderWebhook(ctx context.Context, req *ogen.PaymentProviderWebhookEvent, _ ogen.ReceivePaymentProviderWebhookParams) (*ogen.WebhookAcceptedResponse, error) {
	if strings.TrimSpace(req.ID) == "" {
		return nil, errorResponse(http.StatusBadRequest, "invalid_webhook_payload", "id is required")
	}
	if !req.OccurredAt.After(time.Unix(0, 0)) {
		return nil, errorResponse(http.StatusBadRequest, "invalid_webhook_payload", "occurred_at must be after the Unix epoch")
	}
	if req.Data.TransferID == (uuid.UUID{}) {
		return nil, errorResponse(http.StatusBadRequest, "invalid_webhook_payload", "transfer_id is required")
	}
	status, ok := webhookStatus(req.Type)
	if !ok {
		return nil, errorResponse(http.StatusBadRequest, "invalid_webhook_payload", "unsupported webhook type")
	}
	failureCode := ""
	if value, ok := req.Data.FailureCode.Get(); ok {
		failureCode = value
	}
	if status == "failed" && strings.TrimSpace(failureCode) == "" {
		return nil, errorResponse(http.StatusBadRequest, "invalid_webhook_payload", "failure_code is required for failed transfers")
	}
	providerReference := strings.TrimSpace(req.Data.ProviderReference)
	if providerReference == "" {
		return nil, errorResponse(http.StatusBadRequest, "invalid_webhook_payload", "provider_reference is required")
	}
	err := h.commands.Dispatch(ctx, transferscommands.RecordPaymentProviderWebhook{
		TransferID:        req.Data.TransferID.String(),
		ProviderEventID:   req.ID,
		Status:            status,
		ProviderReference: providerReference,
		FailureCode:       failureCode,
		OccurredAt:        req.OccurredAt.UTC(),
	})
	if err != nil {
		return nil, mapWebhookCommandError(err)
	}
	return &ogen.WebhookAcceptedResponse{Status: ogen.WebhookAcceptedResponseStatusAccepted}, nil
}

func webhookStatus(eventType ogen.PaymentProviderWebhookEventType) (string, bool) {
	switch eventType {
	case ogen.PaymentProviderWebhookEventTypeTransferProcessing:
		return "processing", true
	case ogen.PaymentProviderWebhookEventTypeTransferSettled:
		return "settled", true
	case ogen.PaymentProviderWebhookEventTypeTransferFailed:
		return "failed", true
	default:
		return "", false
	}
}
