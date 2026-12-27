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
	receventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v2"
)

// QueueEntryCalledV2Subscriber handles reception.integration.queue_entry_called.v2.
type QueueEntryCalledV2Subscriber struct {
	cmdBus *command.Bus
}

// NewQueueEntryCalledV2Subscriber constructs QueueEntryCalledV2Subscriber.
func NewQueueEntryCalledV2Subscriber(cmdBus *command.Bus) *QueueEntryCalledV2Subscriber {
	return &QueueEntryCalledV2Subscriber{cmdBus: cmdBus}
}

// Handle verifies canonical headers and dispatches OpenConsultation keyed deterministically by entry_id.
func (s *QueueEntryCalledV2Subscriber) Handle(msg *message.Message) ([]*message.Message, error) {
	envHdr, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return nil, failure.Permanent(fmt.Errorf("invalid envelope headers: %w", err))
	}
	if envHdr.Kind != messaging.KindEvent ||
		envHdr.Scope != messaging.ScopeContract ||
		envHdr.Type != recpublic.EventTypeQueueEntryCalled ||
		envHdr.BC != recpublic.BoundedContext ||
		envHdr.ContentType != messaging.ContentTypeProtobuf ||
		envHdr.Encryption != messaging.EncryptionNone {
		return nil, failure.Permanent(fmt.Errorf("unexpected envelope metadata for queue_entry_called v2"))
	}

	var contract receventsv2.QueueEntryCalled
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return nil, failure.Permanent(fmt.Errorf("unmarshal queue_entry_called v2: %w", err))
	}
	if contract.GetEventId() == "" || contract.GetEventId() != envHdr.EventID {
		return nil, failure.Permanent(fmt.Errorf("event_id header/payload mismatch"))
	}

	openedAt := time.Now().UTC()
	if contract.GetCalledAt() != nil {
		openedAt = contract.GetCalledAt().AsTime().UTC()
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     envHdr.TraceID,
		CausationID: envHdr.EventID,
	})
	err = s.cmdBus.Dispatch(ctx, domain.OpenConsultation{
		ConsultationID: contract.GetEntryId(),
		QueueID:        contract.GetQueueId(),
		EntryID:        contract.GetEntryId(),
		PatientID:      contract.GetPatientId(),
		TicketNumber:   contract.GetTicketNumber(),
		RoomCode:       contract.GetRoomCode(),
		TriagePriority: contract.Priority,
		OpenedAt:       openedAt,
	})
	if err != nil && command.IsRejected(err) {
		return nil, failure.Permanent(err)
	}
	return nil, err
}
