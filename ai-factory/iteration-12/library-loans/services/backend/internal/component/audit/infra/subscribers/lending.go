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

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	lendingeventsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
)

func HandleCopyReturned(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		var ev lendingeventsv1.CopyReturned
		if err := proto.Unmarshal(msg.Payload, &ev); err != nil {
			return fmt.Errorf("unmarshal CopyReturned: %w", err)
		}
		if ev.GetLoanId() == "" || ev.GetPatronId() == "" || ev.GetCopyId() == "" {
			return fmt.Errorf("CopyReturned missing required identifiers")
		}
		returnedAt := time.Now().UTC()
		if ts := ev.GetReturnedAt(); ts != nil && ts.IsValid() {
			returnedAt = ts.AsTime().UTC()
		}
		entryID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("audit:"+ev.GetLoanId())).String()
		cmd := domain.ReturnAuditPolicy(domain.CopyReturnedNotice{
			EntryID:     entryID,
			LoanID:      ev.GetLoanId(),
			PatronID:    ev.GetPatronId(),
			CopyID:      ev.GetCopyId(),
			ReturnedAt:  returnedAt,
			Damaged:     ev.GetDamaged(),
			OverdueDays: ev.GetOverdueDays(),
			RecordedAt:  time.Now().UTC(),
		})
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		return cmdBus.Dispatch(ctx, cmd)
	}
}
