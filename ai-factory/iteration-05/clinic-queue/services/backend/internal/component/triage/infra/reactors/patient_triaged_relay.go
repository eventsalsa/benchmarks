package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/store"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
	triageevents "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/events"
)

type PatientTriagedRelay struct {
	publisher message.Publisher
	topic     string
}

func NewPatientTriagedRelay(publisher message.Publisher, topic string) *PatientTriagedRelay {
	return &PatientTriagedRelay{
		publisher: publisher,
		topic:     topic,
	}
}

func (r *PatientTriagedRelay) Name() string {
	return "patient_triaged_relay"
}

func (r *PatientTriagedRelay) React(ctx context.Context, event store.PersistedEvent) error {
	if event.EventType != "PatientTriaged" {
		return nil
	}
	if event.EventVersion != 1 {
		return failure.Permanent(fmt.Errorf("unsupported PatientTriaged event version %d", event.EventVersion))
	}

	var ev eventsv1.PatientTriaged
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientTriaged payload: %w", err))
	}

	assessedAt := timestamppb.New(ev.AssessedAt)
	if !assessedAt.IsValid() {
		return failure.Permanent(fmt.Errorf("PatientTriaged assessed_at is out of range: %v", ev.AssessedAt))
	}
	payload, err := proto.Marshal(&triageevents.PatientTriagedV1{
		TicketId:   ev.TicketID,
		PatientId:  ev.PatientID,
		Priority:   ev.Priority,
		AssessedAt: assessedAt,
	})
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal PatientTriagedV1: %w", err))
	}

	traceID := ""
	if event.TraceID.Valid {
		traceID = event.TraceID.String
	}
	if traceID == "" {
		traceID = cqrs.TraceIDFromContext(ctx)
	}

	msg := message.NewMessage(watermill.NewUUID(), payload)
	msg.Metadata.Set("event_id", event.EventID.String())
	msg.Metadata.Set("trace_id", traceID)
	msg.SetContext(ctx)

	if err := r.publisher.Publish(r.topic, msg); err != nil {
		return failure.Retryable(fmt.Errorf("publish %s: %w", r.topic, err))
	}
	return nil
}
