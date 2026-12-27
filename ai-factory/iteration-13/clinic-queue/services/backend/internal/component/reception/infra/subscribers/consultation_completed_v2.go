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
	coneventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// ConsultationCompletedV2Subscriber handles consultations.integration.consultation_completed.v2.
type ConsultationCompletedV2Subscriber struct {
	cmdBus *command.Bus
}

// NewConsultationCompletedV2Subscriber constructs ConsultationCompletedV2Subscriber.
func NewConsultationCompletedV2Subscriber(cmdBus *command.Bus) *ConsultationCompletedV2Subscriber {
	return &ConsultationCompletedV2Subscriber{cmdBus: cmdBus}
}

// Handle validates canonical headers, decodes the v2 Protobuf contract, and dispatches CompleteQueueEntry.
func (s *ConsultationCompletedV2Subscriber) Handle(msg *message.Message) ([]*message.Message, error) {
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
		return nil, failure.Permanent(fmt.Errorf("unexpected envelope metadata for consultation_completed v2"))
	}

	var contract coneventsv2.ConsultationCompleted
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return nil, failure.Permanent(fmt.Errorf("unmarshal consultation_completed v2: %w", err))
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
		QueueID:           contract.GetQueueId(),
		EntryID:           contract.GetEntryId(),
		ReferralRequested: contract.GetReferralRequested(),
		ReferralSpecialty: contract.ReferralSpecialty,
		CompletedAt:       completedAt,
	})
	if err != nil && command.IsRejected(err) {
		return nil, failure.Permanent(err)
	}
	return nil, err
}
