package subscribers

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// QueueEntryClosedSubscriber handles reception.integration.queue_entry_closed.v1.
type QueueEntryClosedSubscriber struct {
	cmdBus *command.Bus
}

// NewQueueEntryClosedSubscriber constructs QueueEntryClosedSubscriber.
func NewQueueEntryClosedSubscriber(cmdBus *command.Bus) *QueueEntryClosedSubscriber {
	return &QueueEntryClosedSubscriber{cmdBus: cmdBus}
}

// Handle verifies canonical headers and dispatches AbortConsultation.
func (s *QueueEntryClosedSubscriber) Handle(msg *message.Message) ([]*message.Message, error) {
	envHdr, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return nil, failure.Permanent(fmt.Errorf("invalid envelope headers: %w", err))
	}
	if envHdr.Kind != messaging.KindEvent ||
		envHdr.Scope != messaging.ScopeContract ||
		envHdr.Type != recpublic.EventTypeQueueEntryClosed ||
		envHdr.BC != recpublic.BoundedContext ||
		envHdr.ContentType != messaging.ContentTypeProtobuf ||
		envHdr.Encryption != messaging.EncryptionNone {
		return nil, failure.Permanent(fmt.Errorf("unexpected envelope metadata for queue_entry_closed"))
	}

	var contract receventsv1.QueueEntryClosed
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return nil, failure.Permanent(fmt.Errorf("unmarshal queue_entry_closed: %w", err))
	}
	if contract.GetEventId() == "" || contract.GetEventId() != envHdr.EventID {
		return nil, failure.Permanent(fmt.Errorf("event_id header/payload mismatch"))
	}

	abortedAt := time.Now().UTC()
	if contract.GetClosedAt() != nil {
		abortedAt = contract.GetClosedAt().AsTime().UTC()
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     envHdr.TraceID,
		CausationID: envHdr.EventID,
	})
	err = s.cmdBus.Dispatch(ctx, domain.AbortConsultation{
		ConsultationID: contract.GetEntryId(),
		Reason:         contract.GetReason(),
		AbortedAt:      abortedAt,
	})
	if err != nil && command.IsRejected(err) {
		return nil, failure.Permanent(err)
	}
	return nil, err
}
