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

	consultationseventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// ReferralRequestedHandler implements ReferralTrackingPolicy via "ReferralRequested Inbound ACL".
type ReferralRequestedHandler struct {
	cmdBus *command.Bus
}

// NewReferralRequestedHandler constructs a ReferralRequestedHandler.
func NewReferralRequestedHandler(cmdBus *command.Bus) *ReferralRequestedHandler {
	return &ReferralRequestedHandler{cmdBus: cmdBus}
}

// Handle decodes consultations.integration.referral_requested.v1 fail-closed and dispatches RecordSpecialistReferral.
func (h *ReferralRequestedHandler) Handle(msg *message.Message) error {
	env, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return PermanentError{Err: fmt.Errorf("invalid envelope metadata: %w", err)}
	}
	if env.Kind != messaging.KindEvent || env.Scope != messaging.ScopeContract ||
		env.Type != "ReferralRequested" || env.BC != "consultations" {
		return PermanentError{Err: fmt.Errorf("unexpected envelope header kind=%q scope=%q type=%q bc=%q", env.Kind, env.Scope, env.Type, env.BC)}
	}

	var pb consultationseventsv1.ReferralRequestedIntegrationEvent
	if err := proto.Unmarshal(msg.Payload, &pb); err != nil {
		return PermanentError{Err: fmt.Errorf("decode referral_requested protobuf: %w", err)}
	}
	if pb.GetEventId() == "" || (env.EventID != "" && env.EventID != pb.GetEventId()) {
		return PermanentError{Err: fmt.Errorf("referral_requested event_id missing or mismatched")}
	}
	if _, err := uuid.Parse(pb.GetConsultationId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid consultation_id: %w", err)}
	}
	if _, err := uuid.Parse(pb.GetQueueEntryId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid queue_entry_id: %w", err)}
	}
	if _, err := uuid.Parse(pb.GetPatientId()); err != nil {
		return PermanentError{Err: fmt.Errorf("invalid patient_id: %w", err)}
	}
	if strings.TrimSpace(pb.GetReferralSpecialty()) == "" || pb.GetRequestedAt() == nil || !pb.GetRequestedAt().IsValid() {
		return PermanentError{Err: fmt.Errorf("referral_requested missing referral_specialty or requested_at")}
	}

	cmd := domain.ReferralTrackingPolicy(domain.ReferralRequestedNotice{
		QueueEntryID:      pb.GetQueueEntryId(),
		PatientID:         pb.GetPatientId(),
		ConsultationID:    pb.GetConsultationId(),
		ReferralSpecialty: strings.TrimSpace(pb.GetReferralSpecialty()),
		RequestedAt:       pb.GetRequestedAt().AsTime().UTC(),
	})

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     env.TraceID,
		CausationID: pb.GetEventId(),
	})
	return h.cmdBus.Dispatch(ctx, cmd)
}
