package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

// PatientCalledRelay publishes the PII-free patient called integration contract.
type PatientCalledRelay struct {
	publisher message.Publisher
}

var _ consumer.Reactor = (*PatientCalledRelay)(nil)

func NewPatientCalledRelay(publisher message.Publisher) *PatientCalledRelay {
	return &PatientCalledRelay{publisher: publisher}
}

func (r *PatientCalledRelay) Name() string {
	return "reception.patient_called.integration_relay"
}

type patientCalledPayload struct {
	EntryID   string `json:"entry_id"`
	PatientID string `json:"patient_id"`
	Room      string `json:"room"`
	CalledAt  string `json:"called_at"`
}

func (r *PatientCalledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "PatientCalled" {
		return nil
	}
	var payload patientCalledPayload
	if err := json.Unmarshal(pe.Payload, &payload); err != nil {
		return fmt.Errorf("decode patient called payload: %w", err)
	}
	integration := &public.PatientCalledIntegrationEvent{
		EventId:   pe.EventID.String(),
		EntryId:   payload.EntryID,
		PatientId: payload.PatientID,
		Room:      payload.Room,
		CalledAt:  public.StringToTimestamp(payload.CalledAt),
	}
	return publishContract(ctx, r.publisher, public.TopicPatientCalled, pe, integration)
}

// PatientErasedRelay publishes the PII-free patient erased integration contract.
type PatientErasedRelay struct {
	publisher message.Publisher
}

var _ consumer.Reactor = (*PatientErasedRelay)(nil)

func NewPatientErasedRelay(publisher message.Publisher) *PatientErasedRelay {
	return &PatientErasedRelay{publisher: publisher}
}

func (r *PatientErasedRelay) Name() string {
	return "reception.patient_erased.integration_relay"
}

type patientErasedPayload struct {
	PatientID string `json:"patient_id"`
	ErasedAt  string `json:"erased_at"`
}

func (r *PatientErasedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "PatientErased" {
		return nil
	}
	var payload patientErasedPayload
	if err := json.Unmarshal(pe.Payload, &payload); err != nil {
		return fmt.Errorf("decode patient erased payload: %w", err)
	}
	integration := &public.PatientErasedIntegrationEvent{
		EventId:   pe.EventID.String(),
		PatientId: payload.PatientID,
		ErasedAt:  public.StringToTimestamp(payload.ErasedAt),
	}
	return publishContract(ctx, r.publisher, public.TopicPatientErased, pe, integration)
}

func publishContract(
	ctx context.Context,
	publisher message.Publisher,
	topic string,
	pe store.PersistedEvent,
	msg proto.Message,
) error {
	encoded, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal integration contract %s: %w", topic, err)
	}
	event := message.NewMessageWithContext(ctx, pe.EventID.String(), encoded)
	event.Metadata.Set("event_id", pe.EventID.String())
	event.Metadata.Set("stream_type", pe.StreamType)
	event.Metadata.Set("stream_id", pe.StreamID)
	if pe.TraceID.Valid {
		event.Metadata.Set("trace_id", pe.TraceID.String)
	}
	if pe.CausationID.Valid {
		event.Metadata.Set("causation_id", pe.CausationID.String)
	}
	if err := publisher.Publish(topic, event); err != nil {
		return fmt.Errorf("publish integration contract %s: %w", topic, err)
	}
	return nil
}
