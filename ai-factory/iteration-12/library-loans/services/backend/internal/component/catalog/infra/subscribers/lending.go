package subscribers

import (
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	lendingeventsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
)

func HandleCopyCheckedOut(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		var ev lendingeventsv1.CopyCheckedOut
		if err := proto.Unmarshal(msg.Payload, &ev); err != nil {
			return fmt.Errorf("unmarshal CopyCheckedOut: %w", err)
		}
		if ev.GetCopyId() == "" {
			return fmt.Errorf("CopyCheckedOut missing copy_id")
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		cmd := domain.CopyCheckoutPolicy(domain.CopyCheckedOutNotice{CopyID: ev.GetCopyId()})
		return cmdBus.Dispatch(ctx, cmd)
	}
}

func HandleCopyReturned(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		var ev lendingeventsv1.CopyReturned
		if err := proto.Unmarshal(msg.Payload, &ev); err != nil {
			return fmt.Errorf("unmarshal CopyReturned: %w", err)
		}
		if ev.GetCopyId() == "" {
			return fmt.Errorf("CopyReturned missing copy_id")
		}
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		cmd := domain.CopyReturnDispositionPolicy(domain.CopyReturnedNotice{
			CopyID:  ev.GetCopyId(),
			Damaged: ev.GetDamaged(),
		})
		return cmdBus.Dispatch(ctx, cmd)
	}
}
