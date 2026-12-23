package subscribers

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	ledgercommands "example.com/treasury-ledger/internal/component/ledger/public/commands/v1"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	contractsv1 "example.com/treasury-ledger/internal/component/transfers/public/events/v1"
)

// ContextHook optionally enriches the message context before command dispatch (used for test tracing).
type ContextHook func(ctx context.Context, msg *message.Message) context.Context

// TransferSettledHandler translates the transfers settlement contract into a ledger command.
type TransferSettledHandler struct {
	bus   *command.Bus
	clock func() time.Time
	hook  ContextHook
}

// NewTransferSettledHandler creates the ledger inbound ACL subscriber handler.
func NewTransferSettledHandler(bus *command.Bus, clock func() time.Time) *TransferSettledHandler {
	if clock == nil {
		clock = time.Now
	}
	return &TransferSettledHandler{bus: bus, clock: clock}
}

// WithContextHook installs an optional context decorator.
func (h *TransferSettledHandler) WithContextHook(hook ContextHook) *TransferSettledHandler {
	h.hook = hook
	return h
}

// HandleMessage implements the Watermill consumer handler.
func (h *TransferSettledHandler) HandleMessage(msg *message.Message) error {
	envelope, err := cqrsmessaging.ParseFromMap(map[string]string(msg.Metadata))
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid settlement contract metadata: %w", err))
	}
	if envelope.Kind != cqrsmessaging.KindEvent ||
		envelope.Scope != cqrsmessaging.ScopeContract ||
		envelope.BC != "transfers" ||
		envelope.Type != transferspublic.TopicTransferSettledV1 ||
		envelope.ContentType != cqrsmessaging.ContentTypeProtobuf ||
		envelope.Encryption != cqrsmessaging.EncryptionNone {
		return failure.Permanent(fmt.Errorf("unexpected settlement contract envelope"))
	}
	var contract contractsv1.TransferSettled
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("decode settlement contract: %w", err))
	}
	transferID := contract.GetTransferId()
	parsedTransferID, err := uuid.Parse(transferID)
	if err != nil || parsedTransferID == (uuid.UUID{}) || parsedTransferID.String() != transferID {
		return failure.Permanent(fmt.Errorf("settlement contract transfer_id must be a canonical UUID"))
	}
	settledAt := contract.GetSettledAt()
	if settledAt == nil || !settledAt.IsValid() {
		return failure.Permanent(fmt.Errorf("settlement contract settled_at is invalid"))
	}
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     envelope.TraceID,
		CausationID: envelope.EventID,
	})
	if h.hook != nil {
		ctx = h.hook(ctx, msg)
	}
	return h.bus.Dispatch(ctx, ledgercommands.PostSettlement{
		TransferID:      transferID,
		DebitAccountID:  contract.GetDebitAccountId(),
		CreditAccountID: contract.GetCreditAccountId(),
		AmountMinor:     contract.GetAmountMinor(),
		Currency:        contract.GetCurrency(),
		SettledAt:       settledAt.AsTime(),
		PostedAt:        h.clock().UTC(),
	})
}
