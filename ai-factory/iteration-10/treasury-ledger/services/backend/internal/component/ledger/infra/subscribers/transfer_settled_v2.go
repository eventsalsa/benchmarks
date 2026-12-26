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
	transfersv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v2"
)

// NewTransferSettledV2Subscriber is the Inbound ACL consuming transfers.integration.transfer_settled.v2.
// Standard ledger posting (PostSettlementEntry) runs unconditionally on every settlement.
// High-value settlements (amount_minor >= 1_000_000) additionally dispatch RequestComplianceReview.
func NewTransferSettledV2Subscriber(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		pbEv := &transfersv2.TransferSettledV2{}
		if err := proto.Unmarshal(msg.Payload, pbEv); err != nil {
			return failure.Permanent(fmt.Errorf("unmarshal TransferSettledV2: %w", err))
		}

		tid, err := uuid.Parse(pbEv.GetTransferId())
		if err != nil {
			return failure.Permanent(fmt.Errorf("invalid transfer_id in TransferSettledV2: %w", err))
		}
		entryID := domain.EntryIDForTransfer(tid)

		settledAt := time.Now().UTC()
		if ts := pbEv.GetSettledAt(); ts != nil && ts.IsValid() {
			settledAt = ts.AsTime().UTC()
		}

		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})

		// Unconditional standard ledger posting on every settlement.
		if err := cmdBus.Dispatch(ctx, cmdv1.PostSettlementEntry{
			EntryID:              entryID.String(),
			TransferID:           tid.String(),
			SourceAccountID:      pbEv.GetSourceAccountId(),
			DestinationAccountID: pbEv.GetDestinationAccountId(),
			AmountMinor:          pbEv.GetAmountMinor(),
			Currency:             pbEv.GetCurrency(),
			ProviderReference:    pbEv.GetExternalSettlementRef(),
			PostedAt:             settledAt,
		}); err != nil {
			return fmt.Errorf("dispatch PostSettlementEntry (v2): %w", err)
		}

		// Guarded high-value compliance review (non-blocking alongside ledger posting).
		if pbEv.GetAmountMinor() >= domain.HighValueSettlementThresholdMinor {
			if err := cmdBus.Dispatch(ctx, cmdv1.RequestComplianceReview{
				EntryID:           entryID.String(),
				TransferID:        tid.String(),
				AmountMinor:       pbEv.GetAmountMinor(),
				Currency:          pbEv.GetCurrency(),
				SettlementRail:    pbEv.GetSettlementRail(),
				SettlementBatchID: pbEv.GetSettlementBatchId(),
				RequestedAt:       settledAt,
			}); err != nil {
				return fmt.Errorf("dispatch RequestComplianceReview (v2): %w", err)
			}
		}

		return nil
	}
}
