// Package subscribers implements inbound broker message handlers (ACLs)
// for the ledger bounded context.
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

// SettlementLedgerHandler consumes transfers.integration.transfer_settled.v1,
// validates canonical headers fail-closed, translates via the Inbound ACL,
// and dispatches PostJournalEntry onto command.Bus.
type SettlementLedgerHandler struct {
	cmdBus *command.Bus
}

// NewSettlementLedgerHandler constructs a SettlementLedgerHandler.
func NewSettlementLedgerHandler(cmdBus *command.Bus) (*SettlementLedgerHandler, error) {
	if cmdBus == nil {
		return nil, fmt.Errorf("SettlementLedgerHandler: cmdBus must not be nil")
	}
	return &SettlementLedgerHandler{cmdBus: cmdBus}, nil
}

// HandleMessage decodes and processes a single TransferSettled integration message.
func (h *SettlementLedgerHandler) HandleMessage(msg *message.Message) error {
	if msg == nil {
		return failure.Permanent(fmt.Errorf("nil message"))
	}
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid canonical envelope: %w", err))
	}
	if env.Kind != cqrsmsg.KindEvent || env.Scope != cqrsmsg.ScopeContract ||
		env.Type != transferseventsv1.TopicTransferSettled || env.BC != "transfers" {
		return failure.Permanent(fmt.Errorf("unexpected envelope routing headers: kind=%s scope=%s type=%s bc=%s",
			env.Kind, env.Scope, env.Type, env.BC))
	}

	var pb transferseventsv1.TransferSettled
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return failure.Permanent(fmt.Errorf("decode TransferSettled protobuf: %w", err))
	}
	if pb.GetTransferId() == "" || pb.GetSourceAccountId() == "" || pb.GetDestinationAccountId() == "" {
		return failure.Permanent(fmt.Errorf("TransferSettled missing required IDs"))
	}

	settledAt := time.Now().UTC()
	if ts := pb.GetSettledAt(); ts != nil && ts.IsValid() {
		settledAt = ts.AsTime().UTC()
	}

	notice := domain.SettledTransferNotice{
		TransferID:           pb.GetTransferId(),
		SourceAccountID:      pb.GetSourceAccountId(),
		DestinationAccountID: pb.GetDestinationAccountId(),
		AmountMinor:          pb.GetAmountMinor(),
		Currency:             pb.GetCurrency(),
		ProviderRef:          pb.GetProviderRef(),
		SettledAt:            settledAt,
	}

	// Restore TraceID and CausationID = originating EventID with empty CommandID
	// so command.Bus mints a fresh CommandID.
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
		CommandID:   "",
	})

	cmd := domain.PlanPostJournalEntry(notice, domain.AccountRef{}, domain.AccountRef{}, time.Now().UTC())
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
	return nil
}
