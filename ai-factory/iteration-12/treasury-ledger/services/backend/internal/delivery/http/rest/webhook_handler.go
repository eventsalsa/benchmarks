package rest

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	transferspub "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

// HandlePaymentWebhook handles POST /v1/webhooks/payment-provider after HMAC
// signature and replay-window verification has already succeeded in middleware.
func (h *Handler) HandlePaymentWebhook(ctx context.Context, req *oapi.PaymentWebhookRequest) (oapi.HandlePaymentWebhookRes, error) {
	if !isWebhookVerified(ctx) {
		return mapError(errUnauthorized), nil
	}
	occurredAt := time.Now().UTC()
	if req.OccurredAt.Set {
		occurredAt = req.OccurredAt.Value.UTC()
	}

	var err error
	switch req.Status {
	case oapi.PaymentWebhookRequestStatusSettled:
		err = h.transfersCmd.Dispatch(ctx, &transferscommandsv1.RecordSettlement{
			TransferId:      req.TransferID.String(),
			ProviderEventId: req.ProviderEventID,
			SettledAt:       timestamppb.New(occurredAt),
		})
	case oapi.PaymentWebhookRequestStatusFailed:
		reason := "provider failure"
		if req.Reason.Set && req.Reason.Value != "" {
			reason = req.Reason.Value
		}
		err = h.transfersCmd.Dispatch(ctx, &transferscommandsv1.RecordTransferFailure{
			TransferId:      req.TransferID.String(),
			ProviderEventId: req.ProviderEventID,
			Reason:          reason,
			FailedAt:        timestamppb.New(occurredAt),
		})
	default:
		return mapError(transferspub.ErrInvalidTransfer), nil
	}
	if err != nil {
		return mapError(err), nil
	}
	return &oapi.WebhookAckResponse{Status: "accepted"}, nil
}
