package subscribers

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	eventspb "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/events"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
)

// ErrPermanentMessage marks messages that must not be retried by the router.
var ErrPermanentMessage = errors.New("permanent message error")

// ExpenseApprovedHandler translates ExpenseApprovedV2 messages into QueuePayout commands.
type ExpenseApprovedHandler struct {
	bus *command.Bus
}

// NewExpenseApprovedHandler constructs the inbound ACL subscriber handler.
func NewExpenseApprovedHandler(bus *command.Bus) *ExpenseApprovedHandler {
	return &ExpenseApprovedHandler{bus: bus}
}

// Handle decodes the protobuf contract and dispatches QueuePayout through the command bus.
func (h *ExpenseApprovedHandler) Handle(ctx context.Context, msg *message.Message) error {
	contract := &eventspb.ExpenseApprovedV2{}
	if err := proto.Unmarshal(msg.Payload, contract); err != nil {
		return fmt.Errorf("%w: decode ExpenseApprovedV2: %w", ErrPermanentMessage, err)
	}

	notice := domain.ExpenseApprovedNotice{
		ExpenseID:   contract.GetExpenseId(),
		SubmitterID: contract.GetSubmitterId(),
		ApproverID:  contract.GetApproverId(),
		AmountCents: contract.GetAmountCents(),
		Currency:    contract.GetCurrency(),
		CostCenter:  contract.GetCostCenter(),
	}
	cmd := domain.ExpenseApprovedPolicy(notice)

	dispatchCtx := cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     msg.Metadata.Get("trace_id"),
		CausationID: msg.Metadata.Get("event_id"),
	})
	if err := h.bus.Dispatch(dispatchCtx, cmd); err != nil {
		return err
	}
	return nil
}
