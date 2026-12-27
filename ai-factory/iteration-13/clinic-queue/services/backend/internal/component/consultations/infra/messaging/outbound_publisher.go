package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	pubeventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
	pubeventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v2"
)

// OutboundPublisher publishes consultations integration contracts onto Watermill/NATS JetStream.
type OutboundPublisher interface {
	PublishConsultationCompleted(ctx context.Context, eventID string, ev eventsv1.ConsultationCompleted) error
	PublishConsultationCompletedV2(ctx context.Context, eventID string, ev eventsv2.ConsultationCompleted) error
}

// WatermillOutboundPublisher publishes canonical Protobuf envelopes via Watermill.
type WatermillOutboundPublisher struct {
	pub message.Publisher
}

var _ OutboundPublisher = (*WatermillOutboundPublisher)(nil)

// NewWatermillOutboundPublisher constructs a WatermillOutboundPublisher.
func NewWatermillOutboundPublisher(pub message.Publisher) *WatermillOutboundPublisher {
	return &WatermillOutboundPublisher{pub: pub}
}

// PublishConsultationCompleted publishes consultations.integration.consultation_completed.v1 (zero PII).
func (p *WatermillOutboundPublisher) PublishConsultationCompleted(ctx context.Context, eventID string, ev eventsv1.ConsultationCompleted) error {
	contract := &pubeventsv1.ConsultationCompleted{
		EventId:        eventID,
		ConsultationId: ev.ConsultationID,
		QueueId:        ev.QueueID,
		EntryId:        ev.EntryID,
		PatientId:      ev.PatientID,
		OutcomeCode:    ev.OutcomeCode,
		CompletedAt:    timestamppb.New(ev.CompletedAt.UTC()),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal consultation_completed: %w", err)
	}
	obs, _ := cqrs.ObservabilityFromContext(ctx)
	traceID := obs.TraceID
	if traceID == "" {
		traceID = eventID
	}
	causationID := obs.CausationID
	if causationID == "" {
		causationID = eventID
	}
	envHdr := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.EventTypeConsultationCompleted,
		BC:          public.BoundedContext,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: causationID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))
	if err := envHdr.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply envelope headers: %w", err)
	}
	if ev.PatientID != "" {
		msg.Metadata.Set("subject_id", ev.PatientID)
	}
	return p.pub.Publish(public.TopicConsultationCompleted, msg)
}

// PublishConsultationCompletedV2 publishes consultations.integration.consultation_completed.v2.
// Strictly omits referral_notes and all personal data.
func (p *WatermillOutboundPublisher) PublishConsultationCompletedV2(ctx context.Context, eventID string, ev eventsv2.ConsultationCompleted) error {
	referralRequested := ev.OutcomeCode == "referred" && ev.ReferralSpecialty != nil
	var specialty *string
	if referralRequested {
		specialty = ev.ReferralSpecialty
	}
	contract := &pubeventsv2.ConsultationCompleted{
		EventId:           eventID,
		ConsultationId:    ev.ConsultationID,
		QueueId:           ev.QueueID,
		EntryId:           ev.EntryID,
		PatientId:         ev.PatientID,
		OutcomeCode:       ev.OutcomeCode,
		ReferralRequested: referralRequested,
		ReferralSpecialty: specialty,
		CompletedAt:       timestamppb.New(ev.CompletedAt.UTC()),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal consultation_completed v2: %w", err)
	}
	obs, _ := cqrs.ObservabilityFromContext(ctx)
	traceID := obs.TraceID
	if traceID == "" {
		traceID = eventID
	}
	causationID := obs.CausationID
	if causationID == "" {
		causationID = eventID
	}
	envHdr := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.EventTypeConsultationCompleted,
		BC:          public.BoundedContext,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: causationID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))
	if err := envHdr.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply envelope headers: %w", err)
	}
	if ev.PatientID != "" {
		msg.Metadata.Set("subject_id", ev.PatientID)
	}
	return p.pub.Publish(public.TopicConsultationCompletedV2, msg)
}
