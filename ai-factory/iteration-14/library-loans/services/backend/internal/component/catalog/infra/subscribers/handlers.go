package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	loanspubv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// NewCopyCheckedOutHandler handles loans.integration.copy_checked_out.v1 via CheckoutStatusPolicy.
func NewCopyCheckedOutHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb loanspubv1.CopyCheckedOut
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal CopyCheckedOut: %w", err))
		}
		occurredAt := protohelp.TimeFromProto(pb.GetCheckedOutAt())
		if pb.GetCopyId() == "" || pb.GetLoanId() == "" || occurredAt.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyCheckedOut payload"))
		}
		cmd := domain.CheckoutStatusPolicy(domain.CopyCheckedOutNotice{
			CopyID:     pb.GetCopyId(),
			LoanID:     pb.GetLoanId(),
			OccurredAt: occurredAt,
		})
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     env.TraceID,
			CausationID: env.EventID,
		})
		return cmdBus.Dispatch(ctx, cmd)
	}
}

// NewCopyReturnedHandler handles loans.integration.copy_returned.v1 via ReturnDispositionPolicy.
func NewCopyReturnedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return dlqhook.Permanent(fmt.Errorf("parse metadata: %w", err))
		}
		var pb loanspubv1.CopyReturned
		if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
			return dlqhook.Permanent(fmt.Errorf("unmarshal CopyReturned: %w", err))
		}
		occurredAt := protohelp.TimeFromProto(pb.GetReturnedAt())
		if pb.GetCopyId() == "" || pb.GetLoanId() == "" || occurredAt.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyReturned payload"))
		}
		cmd := domain.ReturnDispositionPolicy(domain.CopyReturnedNotice{
			CopyID:     pb.GetCopyId(),
			LoanID:     pb.GetLoanId(),
			Damaged:    pb.GetDamaged(),
			OccurredAt: occurredAt,
		})
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     env.TraceID,
			CausationID: env.EventID,
		})
		return cmdBus.Dispatch(ctx, cmd)
	}
}
