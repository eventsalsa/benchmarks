package subscribers

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

// SettlementPolicySubscriber is the Inbound ACL translating
// transfers.integration.transfer_settled.v1 into ledger.PostTransferEntry.
type SettlementPolicySubscriber struct {
	bus *command.Bus
}

// NewSettlementPolicySubscriber creates a SettlementPolicySubscriber.
func NewSettlementPolicySubscriber(bus *command.Bus) *SettlementPolicySubscriber {
	return &SettlementPolicySubscriber{bus: bus}
}

// Handle validates metadata and contract payload fail-closed before dispatching.
func (s *SettlementPolicySubscriber) Handle(msg *message.Message) error {
	meta, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid message metadata: %w", err))
	}
	if meta.Type != transferseventsv1.TopicTransferSettled || meta.BC != "transfers" {
		return failure.Permanent(fmt.Errorf("unexpected contract metadata type=%q bc=%q", meta.Type, meta.BC))
	}

	var contract transferseventsv1.TransferSettled
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal TransferSettled contract: %w", err))
	}
	if strings.TrimSpace(contract.GetTransferId()) == "" ||
		strings.TrimSpace(contract.GetSourceAccountId()) == "" ||
		strings.TrimSpace(contract.GetDestinationAccountId()) == "" ||
		contract.GetAmountCents() <= 0 {
		return failure.Permanent(fmt.Errorf("incomplete TransferSettled contract payload"))
	}

	settledAt := time.Now().UTC()
	if ts := contract.GetSettledAt(); ts != nil && ts.IsValid() {
		settledAt = ts.AsTime().UTC()
	}

	notice := domain.TransferSettledNotice{
		TransferID:           contract.GetTransferId(),
		SourceAccountID:      contract.GetSourceAccountId(),
		DestinationAccountID: contract.GetDestinationAccountId(),
		AmountCents:          contract.GetAmountCents(),
		Currency:             contract.GetCurrency(),
		SettledAt:            settledAt,
	}
	cmd := domain.ApplySettlementPolicy(notice)

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     meta.TraceID,
		CausationID: meta.EventID,
	})
	return s.bus.Dispatch(ctx, cmd)
}
