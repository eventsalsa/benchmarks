package subscribers

import (
	"fmt"
	"time"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	lendingeventsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
)

func HandleCopyReturned(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		var ev lendingeventsv1.CopyReturned
		if err := proto.Unmarshal(msg.Payload, &ev); err != nil {
			return fmt.Errorf("unmarshal CopyReturned: %w", err)
		}
		if ev.GetLoanId() == "" || ev.GetPatronId() == "" {
			return fmt.Errorf("CopyReturned missing loan_id or patron_id")
		}
		// Deterministic UUID derived from loan_id so redeliveries stay idempotent.
		fineID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("fine:"+ev.GetLoanId())).String()
		cmd, shouldAssess := domain.LateFeePolicy(domain.CopyReturnedNotice{
			FineID:      fineID,
			LoanID:      ev.GetLoanId(),
			PatronID:    ev.GetPatronId(),
			OverdueDays: ev.GetOverdueDays(),
			AssessedAt:  time.Now().UTC(),
		})
		if !shouldAssess {
			return nil
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		return cmdBus.Dispatch(ctx, cmd)
	}
}
