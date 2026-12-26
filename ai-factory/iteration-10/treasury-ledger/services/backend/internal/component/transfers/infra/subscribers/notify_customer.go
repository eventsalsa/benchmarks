package subscribers

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"

	transfermsg "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

// NewNotifyCustomerSubscriber handles transfers.command.notify_customer_of_settlement.v1
// forwarded from the transactional SQL outbox and dispatches NotifyCustomerOfSettlement.
// Malformed payloads are wrapped with failure.Permanent so PoisonQueueWithFilter routes
// them to eventsalsa.poison immediately without head-of-line blocking.
func NewNotifyCustomerSubscriber(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		var payload transfermsg.NotifySettlementCommandPayload
		if err := json.Unmarshal(msg.Payload, &payload); err != nil {
			return failure.Permanent(fmt.Errorf("decode notify settlement payload: %w", err))
		}
		if strings.TrimSpace(payload.TransferID) == "" {
			return failure.Permanent(fmt.Errorf("notify settlement payload missing transfer_id"))
		}
		if payload.DispatchedAt.IsZero() {
			payload.DispatchedAt = time.Now().UTC()
		}

		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		if err := cmdBus.Dispatch(ctx, cmdv1.NotifyCustomerOfSettlement{
			TransferID:   payload.TransferID,
			DispatchedAt: payload.DispatchedAt,
		}); err != nil {
			return fmt.Errorf("dispatch NotifyCustomerOfSettlement: %w", err)
		}
		return nil
	}
}
