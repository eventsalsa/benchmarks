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

	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgerpbeventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// JournalEntryPostedV2Subscriber implements ReversalConfirmationPolicy via the Inbound ACL.
type JournalEntryPostedV2Subscriber struct {
	cmdBus *command.Bus
}

// NewJournalEntryPostedV2Subscriber constructs a JournalEntryPostedV2Subscriber.
func NewJournalEntryPostedV2Subscriber(cmdBus *command.Bus) (*JournalEntryPostedV2Subscriber, error) {
	if cmdBus == nil {
		return nil, errors.New("transfers subscribers: cmdBus must not be nil")
	}
	return &JournalEntryPostedV2Subscriber{cmdBus: cmdBus}, nil
}

// Handle decodes ledger.integration.journal_entry_posted.v2 fail-closed and dispatches
// ConfirmTransferReversal when entry_type == "reversal" and source_transfer_id is present.
func (s *JournalEntryPostedV2Subscriber) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid messaging envelope: %w", err))
	}
	if env.Type != ledgerpublic.TopicJournalEntryPostedV2 {
		return failure.Permanent(fmt.Errorf("unexpected contract type %q", env.Type))
	}

	var contract ledgerpbeventsv2.JournalEntryPosted
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal JournalEntryPosted v2 contract: %w", err))
	}
	if contract.GetEntryId() == "" || contract.GetEntryType() == "" || contract.GetCurrency() == "" || contract.GetTotalMinor() <= 0 {
		return failure.Permanent(errors.New("JournalEntryPosted v2 contract missing required fields"))
	}
	postedAt, ok := timestamps.ToTime(contract.GetPostedAt())
	if !ok {
		postedAt = time.Now().UTC()
	}

	cmd := domain.PlanReversalConfirmation(domain.JournalEntryPostedV2Notice{
		EntryID:          contract.GetEntryId(),
		SourceTransferID: contract.GetSourceTransferId(),
		EntryType:        contract.GetEntryType(),
		ReversesEntryID:  contract.GetReversesEntryId(),
		Currency:         contract.GetCurrency(),
		TotalMinor:       contract.GetTotalMinor(),
		PostedAt:         postedAt,
	})
	if cmd == nil {
		// Non-reversal or unlinked v2 entry; ignore cleanly.
		return nil
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return s.cmdBus.Dispatch(ctx, *cmd)
}
