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
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferspbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// TransferSettledSubscriber implements JournalPostingPolicy via the Inbound ACL.
type TransferSettledSubscriber struct {
	cmdBus *command.Bus
}

// NewTransferSettledSubscriber constructs a TransferSettledSubscriber.
func NewTransferSettledSubscriber(cmdBus *command.Bus) (*TransferSettledSubscriber, error) {
	if cmdBus == nil {
		return nil, errors.New("ledger subscribers: cmdBus must not be nil")
	}
	return &TransferSettledSubscriber{cmdBus: cmdBus}, nil
}

// Handle decodes transfers.integration.transfer_settled.v1 fail-closed and dispatches PostJournalEntry.
func (s *TransferSettledSubscriber) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid messaging envelope: %w", err))
	}
	if env.Type != transferspublic.TopicTransferSettled {
		return failure.Permanent(fmt.Errorf("unexpected contract type %q", env.Type))
	}

	var contract transferspbeventsv1.TransferSettled
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal TransferSettled contract: %w", err))
	}
	if contract.GetTransferId() == "" ||
		contract.GetSourceAccountId() == "" ||
		contract.GetDestinationAccountId() == "" ||
		contract.GetAmountMinor() <= 0 ||
		contract.GetCurrency() == "" {
		return failure.Permanent(errors.New("TransferSettled contract missing required fields"))
	}
	settledAt, ok := timestamps.ToTime(contract.GetSettledAt())
	if !ok {
		settledAt = time.Now().UTC()
	}

	planned := domain.PlanJournalPosting(domain.TransferSettledNotice{
		TransferID:           contract.GetTransferId(),
		SourceAccountID:      contract.GetSourceAccountId(),
		DestinationAccountID: contract.GetDestinationAccountId(),
		AmountMinor:          contract.GetAmountMinor(),
		Currency:             contract.GetCurrency(),
		ProviderRef:          contract.GetProviderRef(),
		SettledAt:            settledAt,
	})
	pbLines := make([]*cmdsv1.JournalLineInput, len(planned.Lines))
	for i, l := range planned.Lines {
		dir := cmdsv1.LineDirection_LINE_DIRECTION_CREDIT
		if l.Direction == domain.DirectionDebit {
			dir = cmdsv1.LineDirection_LINE_DIRECTION_DEBIT
		}
		pbLines[i] = &cmdsv1.JournalLineInput{
			AccountId:   l.AccountID,
			Direction:   dir,
			AmountMinor: l.AmountMinor,
			Currency:    l.Currency,
		}
	}
	pbCmd := &cmdsv1.PostJournalEntry{
		EntryId:          planned.EntryID,
		SourceTransferId: planned.SourceTransferID,
		IdempotencyKey:   planned.IdempotencyKey,
		Currency:         planned.Currency,
		Description:      planned.Description,
		PostedBy:         planned.PostedBy,
		PostedAt:         timestamps.FromTime(planned.PostedAt),
		Lines:            pbLines,
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return s.cmdBus.Dispatch(ctx, pbCmd)
}
