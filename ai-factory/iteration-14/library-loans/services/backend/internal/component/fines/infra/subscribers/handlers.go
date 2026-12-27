package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	loanspubv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

var fineIDNamespace = uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")

// NewCopyReturnedHandler handles loans.integration.copy_returned.v1 via LateFeePolicy.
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
		returnedAt := protohelp.TimeFromProto(pb.GetReturnedAt())
		if pb.GetLoanId() == "" || pb.GetPatronId() == "" || pb.GetCopyId() == "" || returnedAt.IsZero() {
			return dlqhook.Permanent(fmt.Errorf("invalid CopyReturned payload"))
		}
		fineID := uuid.NewSHA1(fineIDNamespace, []byte("fine:"+pb.GetLoanId())).String()
		cmd := domain.LateFeePolicy(domain.CopyReturnedNotice{
			FineID:      fineID,
			LoanID:      pb.GetLoanId(),
			PatronID:    pb.GetPatronId(),
			CopyID:      pb.GetCopyId(),
			OverdueDays: pb.GetOverdueDays(),
			ReturnedAt:  returnedAt,
		})
		if cmd == nil {
			return nil
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     env.TraceID,
			CausationID: env.EventID,
		})
		return cmdBus.Dispatch(ctx, *cmd)
	}
}
