package subscribers

import (
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	transfersv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

// NewTransferSettledSubscriber is the Inbound ACL consuming transfers.integration.transfer_settled.v1
// from NATS JetStream and dispatching PostSettlementEntry onto the ledger command bus.
// Malformed contracts are wrapped with failure.Permanent so PoisonQueueWithFilter routes
// them to eventsalsa.poison immediately without head-of-line blocking.
func NewTransferSettledSubscriber(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		pbEv := &transfersv1.TransferSettledV1{}
		if err := proto.Unmarshal(msg.Payload, pbEv); err != nil {
			return failure.Permanent(fmt.Errorf("unmarshal TransferSettledV1: %w", err))
		}

		tid, err := uuid.Parse(pbEv.GetTransferId())
		if err != nil {
			return failure.Permanent(fmt.Errorf("invalid transfer_id in TransferSettledV1: %w", err))
		}
		entryID := domain.EntryIDForTransfer(tid)

		postedAt := time.Now().UTC()
		if ts := pbEv.GetSettledAt(); ts != nil && ts.IsValid() {
			postedAt = ts.AsTime().UTC()
		}

		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})

		if err := cmdBus.Dispatch(ctx, cmdv1.PostSettlementEntry{
			EntryID:              entryID.String(),
			TransferID:           tid.String(),
			SourceAccountID:      pbEv.GetSourceAccountId(),
			DestinationAccountID: pbEv.GetDestinationAccountId(),
			AmountMinor:          pbEv.GetAmountMinor(),
			Currency:             pbEv.GetCurrency(),
			ProviderReference:    pbEv.GetProviderReference(),
			PostedAt:             postedAt,
		}); err != nil {
			return fmt.Errorf("dispatch PostSettlementEntry: %w", err)
		}
		return nil
	}
}
