package subscribers

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

// ReversalLedgerHandler consumes transfers.integration.transfer_reversed.v1,
// validates canonical headers fail-closed, translates via the Inbound ACL,
// and dispatches PostReversalJournalEntry onto command.Bus.
type ReversalLedgerHandler struct {
	cmdBus *command.Bus
}

// NewReversalLedgerHandler constructs a ReversalLedgerHandler.
func NewReversalLedgerHandler(cmdBus *command.Bus) (*ReversalLedgerHandler, error) {
	if cmdBus == nil {
		return nil, fmt.Errorf("ReversalLedgerHandler: cmdBus must not be nil")
	}
	return &ReversalLedgerHandler{cmdBus: cmdBus}, nil
}

// HandleMessage decodes and processes a single TransferReversed integration message.
func (h *ReversalLedgerHandler) HandleMessage(msg *message.Message) error {
	if msg == nil {
		return failure.Permanent(fmt.Errorf("nil message"))
	}
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid canonical envelope: %w", err))
	}
	if env.Kind != cqrsmsg.KindEvent || env.Scope != cqrsmsg.ScopeContract ||
		env.Type != transferseventsv1.TopicTransferReversed || env.BC != "transfers" {
		return failure.Permanent(fmt.Errorf("unexpected envelope routing headers: kind=%s scope=%s type=%s bc=%s",
			env.Kind, env.Scope, env.Type, env.BC))
	}

	var pb transferseventsv1.TransferReversed
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return failure.Permanent(fmt.Errorf("decode TransferReversed protobuf: %w", err))
	}
	if pb.GetTransferId() == "" || pb.GetSourceAccountId() == "" || pb.GetDestinationAccountId() == "" || pb.GetReversedBy() == "" || pb.GetReason() == "" {
		return failure.Permanent(fmt.Errorf("TransferReversed missing required fields"))
	}

	reversedAt := time.Now().UTC()
	if ts := pb.GetReversedAt(); ts != nil && ts.IsValid() {
		reversedAt = ts.AsTime().UTC()
	}

	notice := domain.ReversedTransferNotice{
		TransferID:           pb.GetTransferId(),
		SourceAccountID:      pb.GetSourceAccountId(),
		DestinationAccountID: pb.GetDestinationAccountId(),
		AmountMinor:          pb.GetAmountMinor(),
		Currency:             pb.GetCurrency(),
		ProviderRef:          pb.GetProviderRef(),
		ReversedBy:           pb.GetReversedBy(),
		Reason:               pb.GetReason(),
		ReversedAt:           reversedAt,
	}

	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
		CommandID:   "",
	})

	cmd := domain.PlanPostReversalJournalEntry(notice, domain.AccountRef{}, domain.AccountRef{}, time.Now().UTC())
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
	return nil
}
