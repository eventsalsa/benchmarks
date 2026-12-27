// Package subscribers implements catalog inbound ACL handlers for lending integration events.
package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"
	lendingevents "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

// LendingEventsHandler translates lending integration events into catalog policy commands.
type LendingEventsHandler struct {
	Bus *command.Bus
}

// HandleLoanCheckedOut reacts to lending.integration.loan_checked_out.v1.
func (h LendingEventsHandler) HandleLoanCheckedOut(msg *message.Message) error {
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return msgkit.Permanent(fmt.Errorf("catalog invalid loan_checked_out envelope: %w", err))
	}
	if env.Type != lendingpub.TopicLoanCheckedOutV1 {
		return msgkit.Permanent(fmt.Errorf("catalog unexpected type %q on loan_checked_out", env.Type))
	}
	var pb lendingevents.LoanCheckedOut
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("catalog unmarshal loan_checked_out: %w", err))
	}
	if pb.GetCopyId() == "" || pb.GetLoanId() == "" {
		return msgkit.Permanent(fmt.Errorf("catalog loan_checked_out missing copy_id or loan_id"))
	}
	at := time.Now().UTC()
	if pb.GetCheckedOutAt() != nil {
		at = pb.GetCheckedOutAt().AsTime().UTC()
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return h.Bus.Dispatch(ctx, domain.MarkCopyCheckedOut{
		CopyID:    pb.GetCopyId(),
		LoanID:    pb.GetLoanId(),
		CheckedAt: at,
	})
}

// HandleLoanReturned reacts to lending.integration.loan_returned.v1.
func (h LendingEventsHandler) HandleLoanReturned(msg *message.Message) error {
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return msgkit.Permanent(fmt.Errorf("catalog invalid loan_returned envelope: %w", err))
	}
	if env.Type != lendingpub.TopicLoanReturnedV1 {
		return msgkit.Permanent(fmt.Errorf("catalog unexpected type %q on loan_returned", env.Type))
	}
	var pb lendingevents.LoanReturned
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("catalog unmarshal loan_returned: %w", err))
	}
	if pb.GetCopyId() == "" || pb.GetLoanId() == "" {
		return msgkit.Permanent(fmt.Errorf("catalog loan_returned missing copy_id or loan_id"))
	}
	// Use server UTC clock for catalog operational timestamps so caller-supplied
	// business returned_at values (e.g., future dates for overdue simulation) never
	// poison catalog.copies.updated_at or block subsequent releases/checkouts.
	cmd, err := domain.DecideCopyReturnPolicy(domain.LoanReturnedNotice{
		LoanID:     pb.GetLoanId(),
		CopyID:     pb.GetCopyId(),
		Condition:  pb.GetCondition(),
		Notes:      pb.GetNotes(),
		ReturnedAt: time.Now().UTC(),
	})
	if err != nil {
		return msgkit.Permanent(err)
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return h.Bus.Dispatch(ctx, cmd)
}
