// Package reactors implements reception's asynchronous outbox-free relay.
package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/store"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
	eventspublic "clinicqueue/internal/component/reception/public/events"
)

// Publisher publishes a rendered integration contract onto a broker topic.
type Publisher interface {
	Publish(ctx context.Context, topic string, payload []byte, metadata map[string]string) error
}

// PatientCalledRelay tails committed PatientCalled events and publishes the
// zero-PII reception.integration.patient_called.v1 contract without decrypting PII.
type PatientCalledRelay struct {
	publisher Publisher
	topic     string
}

// NewPatientCalledRelay constructs the PatientCalled outbound relay.
func NewPatientCalledRelay(publisher Publisher, topic string) *PatientCalledRelay {
	if publisher == nil || topic == "" {
		panic("reception reactors: publisher and topic are required")
	}
	return &PatientCalledRelay{publisher: publisher, topic: topic}
}

// Name returns the unique reactor name for checkpointing and assignment.
func (r *PatientCalledRelay) Name() string { return "PatientCalledRelay" }

// React translates PatientCalled into the frozen integration contract and publishes it.
func (r *PatientCalledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "PatientCalled" {
		return nil
	}
	var ev eventsv1.PatientCalled
	if err := json.Unmarshal(pe.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("decode PatientCalled: %w", err))
	}
	contract := &eventspublic.PatientCalledV1{
		ClinicId:  ev.ClinicID,
		VisitId:   ev.VisitID,
		PatientId: ev.PatientID,
		Room:      ev.Room,
	}
	if !ev.CalledAt.IsZero() {
		contract.CalledAt = timestamppb.New(ev.CalledAt)
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal PatientCalledV1: %w", err))
	}
	metadata := map[string]string{
		eventspublic.MetadataEventID: pe.EventID.String(),
	}
	if pe.TraceID.Valid && pe.TraceID.String != "" {
		metadata[eventspublic.MetadataTraceID] = pe.TraceID.String
	}
	if err := r.publisher.Publish(ctx, r.topic, payload, metadata); err != nil {
		return failure.Retryable(fmt.Errorf("publish PatientCalledV1: %w", err))
	}
	return nil
}
