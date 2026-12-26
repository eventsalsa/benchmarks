package subscribers

import (
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	consultationsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// ConsultationCompletedHandler consumes consultations.integration.consultation_completed.v1
// and executes ConsultationCompletedPolicy -> CompleteQueueEntryCmd.
type ConsultationCompletedHandler struct {
	bus *command.Bus
}

// NewConsultationCompletedHandler constructs ConsultationCompletedHandler.
func NewConsultationCompletedHandler(bus *command.Bus) *ConsultationCompletedHandler {
	return &ConsultationCompletedHandler{bus: bus}
}

// Handle validates canonical metadata fail-closed, translates the contract, and dispatches follow-up commands.
func (h *ConsultationCompletedHandler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return fmt.Errorf("invalid consultation_completed envelope: %w", err)
	}
	if env.BC != "consultations" || env.Type != "ConsultationCompleted" || env.EventID == "" {
		return fmt.Errorf("unexpected consultation_completed metadata: bc=%s type=%s", env.BC, env.Type)
	}
	var pb consultationsv1.ConsultationCompleted
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return fmt.Errorf("unmarshal ConsultationCompleted: %w", err)
	}
	entryID, err := uuid.Parse(pb.GetEntryId())
	if err != nil || entryID == uuid.Nil() {
		return fmt.Errorf("invalid entry_id in ConsultationCompleted")
	}
	completedAt := time.Now().UTC()
	if pb.GetCompletedAt() != nil && pb.GetCompletedAt().IsValid() {
		completedAt = pb.GetCompletedAt().AsTime().UTC()
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: env.EventID,
	})
	for _, cmd := range domain.OnConsultationCompleted(domain.ConsultationCompletedNotice{
		EntryID:     entryID,
		CompletedAt: completedAt,
	}) {
		if err := h.bus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				return nil
			}
			return err
		}
	}
	return nil
}
