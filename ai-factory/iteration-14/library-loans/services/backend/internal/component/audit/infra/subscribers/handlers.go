package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	loanspubv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

var auditIDNamespace = uuid.MustParse("6ba7b811-9dad-11d1-80b4-00c04fd430c8")

// NewCopyCheckedOutHandler records an immutable checkout audit entry.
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
		if pb.GetLoanId() == "" || pb.GetPatronId() == "" || pb.GetCopyId() == "" || occurredAt.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyCheckedOut payload"))
		}
		recID := uuid.NewSHA1(auditIDNamespace, []byte(domain.ActionCopyCheckedOut+":"+pb.GetLoanId())).String()
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     env.TraceID,
			CausationID: env.EventID,
		})
		return cmdBus.Dispatch(ctx, domain.RecordAuditEntry{
			RecordID:   recID,
			Action:     domain.ActionCopyCheckedOut,
			LoanID:     pb.GetLoanId(),
			PatronID:   pb.GetPatronId(),
			CopyID:     pb.GetCopyId(),
			OccurredAt: occurredAt,
		})
	}
}

// NewCopyReturnedHandler records an immutable return audit entry.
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
		if pb.GetLoanId() == "" || pb.GetPatronId() == "" || pb.GetCopyId() == "" || occurredAt.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyReturned payload"))
		}
		recID := uuid.NewSHA1(auditIDNamespace, []byte(domain.ActionCopyReturned+":"+pb.GetLoanId())).String()
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     env.TraceID,
			CausationID: env.EventID,
		})
		return cmdBus.Dispatch(ctx, domain.RecordAuditEntry{
			RecordID:    recID,
			Action:      domain.ActionCopyReturned,
			LoanID:      pb.GetLoanId(),
			PatronID:    pb.GetPatronId(),
			CopyID:      pb.GetCopyId(),
			Damaged:     pb.GetDamaged(),
			OverdueDays: pb.GetOverdueDays(),
			OccurredAt:  occurredAt,
		})
	}
}
