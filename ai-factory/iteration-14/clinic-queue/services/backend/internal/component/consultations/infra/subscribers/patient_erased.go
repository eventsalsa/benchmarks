package subscribers

import (
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	receptioneventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// PatientErasedHandler implements ConsultationErasurePolicy via "PatientErased Inbound ACL".
type PatientErasedHandler struct {
	cmdBus *command.Bus
}

// NewPatientErasedHandler constructs a PatientErasedHandler.
func NewPatientErasedHandler(cmdBus *command.Bus) *PatientErasedHandler {
	return &PatientErasedHandler{cmdBus: cmdBus}
}

// Handle decodes reception.integration.patient_erased.v1 fail-closed and dispatches EraseConsultationPatientData.
func (h *PatientErasedHandler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return PermanentError{Err: fmt.Errorf("invalid envelope metadata: %w", err)}
	}
	if env.Kind != messaging.KindEvent || env.Scope != messaging.ScopeContract ||
		env.Type != "PatientPersonalDataErased" || env.BC != "reception" {
		return PermanentError{Err: fmt.Errorf("unexpected envelope header kind=%q scope=%q type=%q bc=%q", env.Kind, env.Scope, env.Type, env.BC)}
	}

	var pb receptioneventsv1.PatientErasedIntegrationEvent
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return PermanentError{Err: fmt.Errorf("decode patient_erased protobuf: %w", err)}
	}
	if pb.GetEventId() == "" || (env.EventID != "" && env.EventID != pb.GetEventId()) {
		return PermanentError{Err: fmt.Errorf("patient_erased event_id missing or mismatched")}
	}
	if _, err := uuid.Parse(pb.GetPatientId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid patient_id: %w", err)}
	}
	if pb.GetErasedAt() == nil || !pb.GetErasedAt().IsValid() {
		return PermanentError{Err: fmt.Errorf("patient_erased missing erased_at")}
	}

	cmd := domain.ConsultationErasurePolicy(domain.PatientErasedNotice{
		PatientID: pb.GetPatientId(),
		ErasedAt:  pb.GetErasedAt().AsTime().UTC(),
	})

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: pb.GetEventId(),
	})
	return h.cmdBus.Dispatch(ctx, cmd)
}
