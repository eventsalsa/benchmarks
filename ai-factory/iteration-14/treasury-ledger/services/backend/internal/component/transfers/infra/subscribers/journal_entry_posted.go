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
	ledgerpbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// JournalEntryPostedSubscriber implements LedgerConfirmationPolicy via the Inbound ACL.
type JournalEntryPostedSubscriber struct {
	cmdBus *command.Bus
}

// NewJournalEntryPostedSubscriber constructs a JournalEntryPostedSubscriber.
func NewJournalEntryPostedSubscriber(cmdBus *command.Bus) (*JournalEntryPostedSubscriber, error) {
	if cmdBus == nil {
		return nil, errors.New("transfers subscribers: cmdBus must not be nil")
	}
	return &JournalEntryPostedSubscriber{cmdBus: cmdBus}, nil
}

// Handle decodes ledger.integration.journal_entry_posted.v1 fail-closed and dispatches ConfirmLedgerPosting.
func (s *JournalEntryPostedSubscriber) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid messaging envelope: %w", err))
	}
	if env.Type != ledgerpublic.TopicJournalEntryPosted {
		return failure.Permanent(fmt.Errorf("unexpected contract type %q", env.Type))
	}

	var contract ledgerpbeventsv1.JournalEntryPosted
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("unmarshal JournalEntryPosted contract: %w", err))
	}
	if contract.GetEntryId() == "" || contract.GetCurrency() == "" || contract.GetTotalMinor() <= 0 {
		return failure.Permanent(errors.New("JournalEntryPosted contract missing required fields"))
	}
	postedAt, ok := timestamps.ToTime(contract.GetPostedAt())
	if !ok {
		postedAt = time.Now().UTC()
	}

	cmd := domain.PlanLedgerConfirmation(domain.JournalEntryPostedNotice{
		EntryID:          contract.GetEntryId(),
		SourceTransferID: contract.GetSourceTransferId(),
		Currency:         contract.GetCurrency(),
		TotalMinor:       contract.GetTotalMinor(),
		PostedAt:         postedAt,
	})
	if cmd == nil {
		// Unlinked manual ledger entry; ignore cleanly.
		return nil
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return s.cmdBus.Dispatch(ctx, *cmd)
}
