package subscribers

import (
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	consultationEvents "github.com/clinic-queue/backend/internal/component/consultation/public/events"
	"github.com/clinic-queue/backend/internal/component/reception/public/commands"
)

// NewConsultationRecordedHandler translates consultation.integration.consultation_recorded.v1 into CompleteQueueEntryV1.
func NewConsultationRecordedHandler(cmdBus *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		ctx := msg.Context()
		env, err := messaging.ParseFromMap(msg.Metadata)
		if err != nil {
			return failure.Permanent(fmt.Errorf("consultation_recorded: invalid envelope: %w", err))
		}
		if env.Type != consultationEvents.TopicConsultationRecordedV1 || env.BC != consultationEvents.BoundedContext {
			return failure.Permanent(fmt.Errorf("consultation_recorded: unexpected routing metadata type=%s bc=%s", env.Type, env.BC))
		}

		var contract consultationEvents.ConsultationRecordedV1
		if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
			return failure.Permanent(fmt.Errorf("consultation_recorded: unmarshal proto: %w", err))
		}
		if contract.EventId == "" || contract.EventId != env.EventID {
			return failure.Permanent(fmt.Errorf("consultation_recorded: event_id mismatch payload=%q meta=%q", contract.EventId, env.EventID))
		}
		entryID, err := uuid.Parse(contract.EntryId)
		if err != nil {
			return failure.Permanent(err)
		}
		consultationID, err := uuid.Parse(contract.ConsultationId)
		if err != nil {
			return failure.Permanent(err)
		}
		completedAt := time.Now().UTC()
		if contract.RecordedAt != nil && contract.RecordedAt.IsValid() {
			completedAt = contract.RecordedAt.AsTime().UTC()
		}

		ctx = cqrs.WithObservability(ctx, cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		err = cmdBus.Dispatch(ctx, commands.CompleteQueueEntryV1{
			EntryID:        entryID,
			ConsultationID: consultationID,
			CompletedAt:    completedAt,
		})
		if err != nil && command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
}
