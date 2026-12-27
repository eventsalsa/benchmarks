package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/envelope"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	pubeventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
	pubeventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v2"
)

// SealedAlgorithmAES256GCM is the allowed stateless transit encryption algorithm.
const SealedAlgorithmAES256GCM = "aes-256-gcm"

// OutboundPublisher seals and publishes reception integration contracts onto Watermill/NATS JetStream.
type OutboundPublisher interface {
	PublishPatientRegistered(ctx context.Context, eventID string, ev eventsv1.PatientRegistered) error
	PublishPatientErased(ctx context.Context, eventID string, ev eventsv1.PatientErased) error
	PublishQueueEntryCalled(ctx context.Context, eventID string, ev eventsv1.QueueEntryCalled) error
	PublishQueueEntryCalledV2(ctx context.Context, eventID string, ev eventsv2.QueueEntryCalled) error
	PublishQueueEntryClosed(ctx context.Context, eventID, queueID, entryID, patientID, ticketNumber, reason string, closedAt *timestamppb.Timestamp) error
}

// WatermillOutboundPublisher publishes canonical Protobuf envelopes via Watermill.
type WatermillOutboundPublisher struct {
	pub message.Publisher
	env *envelope.Envelope
}

var _ OutboundPublisher = (*WatermillOutboundPublisher)(nil)

// NewWatermillOutboundPublisher constructs a WatermillOutboundPublisher.
func NewWatermillOutboundPublisher(pub message.Publisher, env *envelope.Envelope) *WatermillOutboundPublisher {
	return &WatermillOutboundPublisher{pub: pub, env: env}
}

func (p *WatermillOutboundPublisher) publish(
	ctx context.Context,
	topic, eventID, eventType, subjectID string,
	contract proto.Message,
) error {
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", eventType, err)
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
		Type:        eventType,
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
	if subjectID != "" {
		msg.Metadata.Set("subject_id", subjectID)
	}
	return p.pub.Publish(topic, msg)
}

// PublishPatientRegistered seals full_name and date_of_birth in a stateless SealedPayload (omitting email and phone).
func (p *WatermillOutboundPublisher) PublishPatientRegistered(ctx context.Context, eventID string, ev eventsv1.PatientRegistered) error {
	piiBytes, err := proto.Marshal(&pubeventsv1.PatientPersonalData{
		FullName:    ev.FullName,
		DateOfBirth: ev.DateOfBirth,
	})
	if err != nil {
		return fmt.Errorf("marshal patient personal data: %w", err)
	}
	aad, err := messaging.BuildAAD(eventID, public.EventTypePatientRegistered, public.BoundedContext)
	if err != nil {
		return fmt.Errorf("build transit AAD: %w", err)
	}
	blob, err := p.env.Seal(ctx, piiBytes, aad)
	if err != nil {
		return fmt.Errorf("seal patient PII: %w", err)
	}
	contract := &pubeventsv1.PatientRegistered{
		EventId:   eventID,
		PatientId: ev.PatientID,
		SealedPii: &pubeventsv1.SealedPayload{
			Algorithm:  SealedAlgorithmAES256GCM,
			KekId:      blob.KEKID,
			WrappedDek: blob.WrappedDEK,
			Ciphertext: blob.Ciphertext,
		},
		RegisteredAt: timestamppb.New(ev.RegisteredAt.UTC()),
	}
	return p.publish(ctx, public.TopicPatientRegistered, eventID, public.EventTypePatientRegistered, ev.PatientID, contract)
}

// PublishPatientErased publishes reception.integration.patient_erased.v1.
func (p *WatermillOutboundPublisher) PublishPatientErased(ctx context.Context, eventID string, ev eventsv1.PatientErased) error {
	contract := &pubeventsv1.PatientErased{
		EventId:   eventID,
		PatientId: ev.PatientID,
		Reason:    ev.Reason,
		ErasedAt:  timestamppb.New(ev.ErasedAt.UTC()),
	}
	return p.publish(ctx, public.TopicPatientErased, eventID, public.EventTypePatientErased, ev.PatientID, contract)
}

// PublishQueueEntryCalled publishes reception.integration.queue_entry_called.v1.
func (p *WatermillOutboundPublisher) PublishQueueEntryCalled(ctx context.Context, eventID string, ev eventsv1.QueueEntryCalled) error {
	contract := &pubeventsv1.QueueEntryCalled{
		EventId:      eventID,
		QueueId:      ev.QueueID,
		EntryId:      ev.EntryID,
		PatientId:    ev.PatientID,
		TicketNumber: ev.TicketNumber,
		RoomCode:     ev.RoomCode,
		CalledAt:     timestamppb.New(ev.CalledAt.UTC()),
	}
	return p.publish(ctx, public.TopicQueueEntryCalled, eventID, public.EventTypeQueueEntryCalled, ev.PatientID, contract)
}

// PublishQueueEntryCalledV2 publishes reception.integration.queue_entry_called.v2 (carrying optional priority, zero PII).
func (p *WatermillOutboundPublisher) PublishQueueEntryCalledV2(ctx context.Context, eventID string, ev eventsv2.QueueEntryCalled) error {
	contract := &pubeventsv2.QueueEntryCalled{
		EventId:      eventID,
		QueueId:      ev.QueueID,
		EntryId:      ev.EntryID,
		PatientId:    ev.PatientID,
		TicketNumber: ev.TicketNumber,
		RoomCode:     ev.RoomCode,
		Priority:     ev.Priority,
		CalledAt:     timestamppb.New(ev.CalledAt.UTC()),
	}
	return p.publish(ctx, public.TopicQueueEntryCalledV2, eventID, public.EventTypeQueueEntryCalled, ev.PatientID, contract)
}

// PublishQueueEntryClosed publishes reception.integration.queue_entry_closed.v1.
func (p *WatermillOutboundPublisher) PublishQueueEntryClosed(ctx context.Context, eventID, queueID, entryID, patientID, ticketNumber, reason string, closedAt *timestamppb.Timestamp) error {
	contract := &pubeventsv1.QueueEntryClosed{
		EventId:      eventID,
		QueueId:      queueID,
		EntryId:      entryID,
		PatientId:    patientID,
		TicketNumber: ticketNumber,
		Reason:       reason,
		ClosedAt:     closedAt,
	}
	return p.publish(ctx, public.TopicQueueEntryClosed, eventID, public.EventTypeQueueEntryClosed, patientID, contract)
}
