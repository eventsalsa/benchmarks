package subscribers

import (
	"fmt"
	"log/slog"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	commandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	publiceventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

// TransferSettledSubscriber translates transfers.integration.transfer_settled.v1
// into ledger.PostSettlementEntry and dispatches it on the command bus.
type TransferSettledSubscriber struct {
	cmdBus *command.Bus
	logger *slog.Logger
}

// NewTransferSettledSubscriber constructs a TransferSettledSubscriber.
func NewTransferSettledSubscriber(cmdBus *command.Bus, logger *slog.Logger) *TransferSettledSubscriber {
	return &TransferSettledSubscriber{
		cmdBus: cmdBus,
		logger: logger,
	}
}

// Handle decodes a Protobuf TransferSettled contract and dispatches PostSettlementEntry.
func (s *TransferSettledSubscriber) Handle(msg *message.Message) error {
	var ev publiceventsv1.TransferSettled
	if err := proto.Unmarshal(msg.Payload, &ev); err != nil {
		return fmt.Errorf("unmarshal TransferSettled contract: %w", err)
	}
	if ev.GetTransferId() == "" || ev.GetSourceAccountId() == "" || ev.GetDestinationAccountId() == "" || ev.GetAmountCents() <= 0 {
		return fmt.Errorf("invalid TransferSettled contract payload")
	}

	ctx := msg.Context()
	traceID := msg.Metadata.Get(messaging.MetaTraceID)
	eventID := msg.Metadata.Get(messaging.MetaEventID)
	if traceID != "" || eventID != "" {
		ctx = cqrs.WithObservability(ctx, cqrs.Observability{
			TraceID:     traceID,
			CausationID: eventID,
		})
	}

	cmd := &commandsv1.PostSettlementEntry{
		EntryId:           ev.GetTransferId(), // deterministic idempotency per transfer_id
		TransferId:        ev.GetTransferId(),
		DebitAccountId:    ev.GetSourceAccountId(),
		CreditAccountId:   ev.GetDestinationAccountId(),
		AmountCents:       ev.GetAmountCents(),
		Currency:          ev.GetCurrency(),
		ProviderReference: ev.GetProviderReference(),
	}

	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		return err
	}
	s.logger.Info("posted settlement ledger entry",
		"transfer_id", ev.GetTransferId(),
		"amount_cents", ev.GetAmountCents(),
		"currency", ev.GetCurrency(),
	)
	return nil
}
