package subscribers

import (
	"errors"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferspbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// TransferReversedSubscriber implements ReversalPostingPolicy via the Inbound ACL.
type TransferReversedSubscriber struct {
	cmdBus *command.Bus
}

// NewTransferReversedSubscriber constructs a TransferReversedSubscriber.
func NewTransferReversedSubscriber(cmdBus *command.Bus) (*TransferReversedSubscriber, error) {
	if cmdBus == nil {
		return nil, errors.New("ledger subscribers: cmdBus must not be nil")
	}
	return &TransferReversedSubscriber{cmdBus: cmdBus}, nil
}

// Handle decodes transfers.integration.transfer_reversed.v1 fail-closed and dispatches
// a reversing domain.PostJournalEntry command with swapped debit/credit legs.
func (s *TransferReversedSubscriber) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid messaging envelope: %w", err))
	}
	if env.Type != transferspublic.TopicTransferReversed {
		return failure.Permanent(fmt.Errorf("unexpected contract type %q", env.Type))
	}

	var contract transferspbeventsv1.TransferReversed
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal TransferReversed contract: %w", err))
	}
	if contract.GetTransferId() == "" ||
		contract.GetOriginalJournalEntryId() == "" ||
		contract.GetSourceAccountId() == "" ||
		contract.GetDestinationAccountId() == "" ||
		contract.GetAmountMinor() <= 0 ||
		contract.GetCurrency() == "" {
		return failure.Permanent(errors.New("TransferReversed contract missing required fields"))
	}
	reversedAt, ok := timestamps.ToTime(contract.GetReversedAt())
	if !ok {
		reversedAt = time.Now().UTC()
	}

	planned := domain.PlanReversalPosting(domain.TransferReversedNotice{
		TransferID:             contract.GetTransferId(),
		OriginalJournalEntryID: contract.GetOriginalJournalEntryId(),
		SourceAccountID:        contract.GetSourceAccountId(),
		DestinationAccountID:   contract.GetDestinationAccountId(),
		AmountMinor:            contract.GetAmountMinor(),
		Currency:               contract.GetCurrency(),
		ReversedBy:             contract.GetReversedBy(),
		Reason:                 contract.GetReason(),
		ReversedAt:             reversedAt,
	})

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return s.cmdBus.Dispatch(ctx, planned)
}
