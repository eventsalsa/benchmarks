package subscribers

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	receptioneventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

// consultationNamespace deterministically maps queue_entry_id -> consultation_id for idempotent retries.
var consultationNamespace = uuid.MustParse("8b3f5e7d-2f44-4a51-94c8-2f4739a10001")

// PatientCalledHandler implements ConsultationIntakePolicy via "PatientCalled Legacy Inbound ACL".
type PatientCalledHandler struct {
	cmdBus *command.Bus
}

// NewPatientCalledHandler constructs a legacy v1 PatientCalledHandler.
func NewPatientCalledHandler(cmdBus *command.Bus) *PatientCalledHandler {
	return &PatientCalledHandler{cmdBus: cmdBus}
}

// Handle decodes legacy reception.integration.patient_called.v1 fail-closed and dispatches PrepareConsultation.
func (h *PatientCalledHandler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return PermanentError{Err: fmt.Errorf("invalid envelope metadata: %w", err)}
	}
	if env.Kind != messaging.KindEvent || env.Scope != messaging.ScopeContract ||
		env.Type != "PatientCalled" || env.BC != "reception" {
		return PermanentError{Err: fmt.Errorf("unexpected envelope header kind=%q scope=%q type=%q bc=%q", env.Kind, env.Scope, env.Type, env.BC)}
	}

	var pb receptioneventsv1.PatientCalledIntegrationEvent
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return PermanentError{Err: fmt.Errorf("decode patient_called v1 protobuf: %w", err)}
	}
	if pb.GetEventId() == "" || (env.EventID != "" && env.EventID != pb.GetEventId()) {
		return PermanentError{Err: fmt.Errorf("patient_called v1 event_id missing or mismatched")}
	}
	if _, err := uuid.Parse(pb.GetQueueEntryId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid queue_entry_id: %w", err)}
	}
	if _, err := uuid.Parse(pb.GetPatientId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid patient_id: %w", err)}
	}
	if pb.GetCalledBy() == "" || pb.GetCalledAt() == nil || !pb.GetCalledAt().IsValid() {
		return PermanentError{Err: fmt.Errorf("patient_called v1 missing called_by or called_at")}
	}

	consultationID := uuid.NewSHA1(consultationNamespace, []byte(pb.GetQueueEntryId())).String()
	cmd := domain.ConsultationIntakePolicy(domain.PatientCalledNotice{
		ConsultationID: consultationID,
		QueueEntryID:   pb.GetQueueEntryId(),
		PatientID:      pb.GetPatientId(),
		CalledBy:       pb.GetCalledBy(),
		CalledAt:       pb.GetCalledAt().AsTime().UTC(),
	})

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: pb.GetEventId(),
	})
	return h.cmdBus.Dispatch(ctx, cmd)
}

// PatientCalledV2Handler implements ConsultationIntakePolicy via "PatientCalled Inbound ACL".
type PatientCalledV2Handler struct {
	cmdBus *command.Bus
}

// NewPatientCalledV2Handler constructs a v2 PatientCalledV2Handler.
func NewPatientCalledV2Handler(cmdBus *command.Bus) *PatientCalledV2Handler {
	return &PatientCalledV2Handler{cmdBus: cmdBus}
}

// Handle decodes reception.integration.patient_called.v2 fail-closed and dispatches PrepareConsultation
// with triage_priority populated.
func (h *PatientCalledV2Handler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return PermanentError{Err: fmt.Errorf("invalid envelope metadata: %w", err)}
	}
	if env.Kind != messaging.KindEvent || env.Scope != messaging.ScopeContract ||
		env.Type != "PatientCalled" || env.BC != "reception" {
		return PermanentError{Err: fmt.Errorf("unexpected envelope header kind=%q scope=%q type=%q bc=%q", env.Kind, env.Scope, env.Type, env.BC)}
	}

	var pb receptioneventsv1.PatientCalledV2IntegrationEvent
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return PermanentError{Err: fmt.Errorf("decode patient_called v2 protobuf: %w", err)}
	}
	if pb.GetEventId() == "" || (env.EventID != "" && env.EventID != pb.GetEventId()) {
		return PermanentError{Err: fmt.Errorf("patient_called v2 event_id missing or mismatched")}
	}
	if _, err := uuid.Parse(pb.GetQueueEntryId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid queue_entry_id: %w", err)}
	}
	if _, err := uuid.Parse(pb.GetPatientId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid patient_id: %w", err)}
	}
	if pb.GetCalledBy() == "" || pb.GetCalledAt() == nil || !pb.GetCalledAt().IsValid() {
		return PermanentError{Err: fmt.Errorf("patient_called v2 missing called_by or called_at")}
	}
	prio := strings.TrimSpace(pb.GetPriority())
	if prio == "" {
		return PermanentError{Err: fmt.Errorf("patient_called v2 missing priority")}
	}

	consultationID := uuid.NewSHA1(consultationNamespace, []byte(pb.GetQueueEntryId())).String()
	cmd := domain.ConsultationIntakePolicy(domain.PatientCalledNotice{
		ConsultationID: consultationID,
		QueueEntryID:   pb.GetQueueEntryId(),
		PatientID:      pb.GetPatientId(),
		CalledBy:       pb.GetCalledBy(),
		CalledAt:       pb.GetCalledAt().AsTime().UTC(),
		TriagePriority: &prio,
	})

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: pb.GetEventId(),
	})
	return h.cmdBus.Dispatch(ctx, cmd)
}
