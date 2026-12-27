// Package subscribers implements billing inbound ACL handlers for lending integration events.
package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/billing/domain"
	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"
	lendingevents "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
)

// LendingEventsHandler translates lending.integration.loan_returned.v1 into AssessLateFee when overdue.
type LendingEventsHandler struct {
	Bus *command.Bus
}

// HandleLoanReturned dispatches AssessLateFee strictly when overdue_days > 0.
func (h LendingEventsHandler) HandleLoanReturned(msg *message.Message) error {
	env, err := cqrsmsg.ParseFromMap(msg.Metadata)
	if err != nil {
		return msgkit.Permanent(fmt.Errorf("billing invalid loan_returned envelope: %w", err))
	}
	if env.Type != lendingpub.TopicLoanReturnedV1 {
		return msgkit.Permanent(fmt.Errorf("billing unexpected type %q on loan_returned", env.Type))
	}
	var pb lendingevents.LoanReturned
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return msgkit.Permanent(fmt.Errorf("billing unmarshal loan_returned: %w", err))
	}
	if pb.GetLoanId() == "" || pb.GetPatronId() == "" || pb.GetCopyId() == "" {
		return msgkit.Permanent(fmt.Errorf("billing loan_returned missing identifiers"))
	}
	at := time.Now().UTC()
	if pb.GetReturnedAt() != nil {
		at = pb.GetReturnedAt().AsTime().UTC()
	}
	// Deterministic fine ID derived from loan_id namespace keeps replays aligned.
	fineID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("fine:"+pb.GetLoanId())).String()
	cmd := domain.DecideLateFeePolicy(domain.LoanReturnedNotice{
		LoanID:      pb.GetLoanId(),
		PatronID:    pb.GetPatronId(),
		CopyID:      pb.GetCopyId(),
		OverdueDays: pb.GetOverdueDays(),
		ReturnedAt:  at,
	}, fineID)
	if cmd == nil {
		return nil
	}
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	return h.Bus.Dispatch(ctx, *cmd)
}
