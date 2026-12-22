package reactors

import (
	"context"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
	"clinic-queue/backend/internal/component/reception/infra/messaging"
	"clinic-queue/backend/internal/component/reception/infra/persistence"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

// PatientErasedRelay publishes the non-PII PatientErasedV1 cross-context erasure fan-out.
type PatientErasedRelay struct {
	DB        eventsalsaenc.DBTX
	Keys      *persistence.Keys
	Publisher message.Publisher
}

// Name returns the unique consumer handler name for the PatientErased relay.
func (r *PatientErasedRelay) Name() string {
	return "reception.patient_erased_relay_v1"
}

// React translates a settled PatientErased event into PatientErasedV1.
func (r *PatientErasedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoder, err := persistence.NewEventDecoder(r.Keys, r.DB)
	if err != nil {
		return err
	}
	defer decoder.Close()
	decoded, err := decoder.Decode(ctx, pe)
	if err != nil {
		return err
	}
	event, ok := decoded.(v1.PatientErased)
	if !ok {
		return nil
	}
	eventID := pe.EventID.String()
	contract := &publicevents.PatientErasedV1{
		EventId:   eventID,
		PatientId: event.PatientID,
	}
	if !event.ErasedAt.IsZero() {
		contract.ErasedAt = timestamppb.New(event.ErasedAt)
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal PatientErasedV1: %w", err)
	}
	metadata, err := messaging.NewContractMetadata(
		publicevents.ContractTypePatientErasedV1,
		eventID,
		pe.TraceID.String,
		pe.CausationID.String,
	)
	if err != nil {
		return err
	}
	msg := messaging.NewContractMessage(eventID, payload, metadata)
	return r.Publisher.Publish(publicevents.TopicPatientErasedV1, msg)
}
