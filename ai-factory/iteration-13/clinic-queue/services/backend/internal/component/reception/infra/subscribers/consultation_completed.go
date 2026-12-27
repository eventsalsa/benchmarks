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

	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	coneventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// ConsultationCompletedSubscriber handles consultations.integration.consultation_completed.v1.
type ConsultationCompletedSubscriber struct {
	cmdBus *command.Bus
}

// NewConsultationCompletedSubscriber constructs ConsultationCompletedSubscriber.
func NewConsultationCompletedSubscriber(cmdBus *command.Bus) *ConsultationCompletedSubscriber {
	return &ConsultationCompletedSubscriber{cmdBus: cmdBus}
}

// Handle validates canonical headers, decodes the Protobuf contract, and dispatches CompleteQueueEntry.
func (s *ConsultationCompletedSubscriber) Handle(msg *message.Message) ([]*message.Message, error) {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return nil, failure.Permanent(fmt.Errorf("invalid envelope headers: %w", err))
	}
	if env.Kind != messaging.KindEvent ||
		env.Scope != messaging.ScopeContract ||
		env.Type != conpublic.EventTypeConsultationCompleted ||
		env.BC != conpublic.BoundedContext ||
		env.ContentType != messaging.ContentTypeProtobuf ||
		env.Encryption != messaging.EncryptionNone {
		return nil, failure.Permanent(fmt.Errorf("unexpected envelope metadata for consultation_completed"))
	}

	var contract coneventsv1.ConsultationCompleted
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return nil, failure.Permanent(fmt.Errorf("unmarshal consultation_completed: %w", err))
	}
	if contract.GetEventId() == "" || contract.GetEventId() != env.EventID {
		return nil, failure.Permanent(fmt.Errorf("event_id header/payload mismatch"))
	}
	completedAt := time.Now().UTC()
	if contract.GetCompletedAt() != nil {
		completedAt = contract.GetCompletedAt().AsTime().UTC()
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	err = s.cmdBus.Dispatch(ctx, domain.CompleteQueueEntry{
		QueueID:     contract.GetQueueId(),
		EntryID:     contract.GetEntryId(),
		CompletedAt: completedAt,
	})
	if err != nil && command.IsRejected(err) {
		return nil, failure.Permanent(err)
	}
	return nil, err
}
