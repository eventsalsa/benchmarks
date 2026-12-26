package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// NotificationReactor delivers non-PII settlement and failure notifications via NotificationGateway.
type NotificationReactor struct {
	redactedCodec *persistence.Codec[struct{}]
	gateway       *gateways.NotificationGatewayClient
}

func NewNotificationReactor(
	redactedCodec *persistence.Codec[struct{}],
	gateway *gateways.NotificationGatewayClient,
) *NotificationReactor {
	return &NotificationReactor{
		redactedCodec: redactedCodec,
		gateway:       gateway,
	}
}

func (r *NotificationReactor) Name() string {
	return "transfers.notification_delivery_policy"
}

func (r *NotificationReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.redactedCodec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("notification_reactor decode %s: %w", pe.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.TransferNotificationDispatched:
		return r.gateway.SendNotification(ctx, gateways.NotificationRequest{
			TransferID: ev.TransferID.String(),
			CustomerID: ev.CustomerID.String(),
			Kind:       ev.NotificationKind,
		})
	case eventsv1.TransferFailed:
		return r.gateway.SendNotification(ctx, gateways.NotificationRequest{
			TransferID: ev.TransferID.String(),
			CustomerID: ev.CustomerID.String(),
			Kind:       "transfer_failed",
			Reason:     ev.Reason,
		})
	default:
		return nil
	}
}
