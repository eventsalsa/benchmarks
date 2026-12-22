package reactors

import (
	"context"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
	"clinic-queue/backend/internal/component/reception/infra/messaging"
	"clinic-queue/backend/internal/component/reception/infra/persistence"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

// PatientCalledRelay seals PatientCalled into the versioned PatientCalledV1 Watermill topic.
type PatientCalledRelay struct {
	DB              eventsalsaenc.DBTX
	Keys            *persistence.Keys
	TransitEnvelope *envelope.Envelope
	Publisher       message.Publisher
}

// Name returns the unique consumer handler name for the PatientCalled relay.
func (r *PatientCalledRelay) Name() string {
	return "reception.patient_called_relay_v1"
}

// React translates a settled PatientCalled event into a sealed cross-context contract.
func (r *PatientCalledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoder, err := persistence.NewEventDecoder(r.Keys, r.DB)
	if err != nil {
		return err
	}
	defer decoder.Close()
	decoded, err := decoder.Decode(ctx, pe)
	if err != nil {
		return err
	}
	event, ok := decoded.(v1.PatientCalled)
	if !ok {
		return nil
	}
	eventID := pe.EventID.String()
	payloadProto, err := proto.Marshal(&publicevents.PatientCalledPayloadV1{
		DisplayName: event.DisplayName,
	})
	if err != nil {
		return fmt.Errorf("marshal PatientCalled sealed payload: %w", err)
	}
	aad, err := messaging.BuildContractAAD(eventID, publicevents.ContractTypePatientCalledV1)
	if err != nil {
		return err
	}
	sealed, err := r.TransitEnvelope.Seal(ctx, payloadProto, aad)
	if err != nil {
		return fmt.Errorf("seal PatientCalled payload: %w", err)
	}
	contract := &publicevents.PatientCalledV1{
		EventId:      eventID,
		QueueEntryId: event.QueueEntryID,
		PatientId:    event.PatientID,
		Room:         event.Room,
		SealedPayload: &publicevents.SealedPayload{
			Algorithm:  publicevents.SealedPayloadAlgorithmAES256GCM,
			KekId:      sealed.KEKID,
			WrappedDek: sealed.WrappedDEK,
			Ciphertext: sealed.Ciphertext,
		},
	}
	if !event.CalledAt.IsZero() {
		contract.CalledAt = timestamppb.New(event.CalledAt)
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal PatientCalledV1: %w", err)
	}
	metadata, err := messaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		eventID,
		pe.TraceID.String,
		pe.CausationID.String,
	)
	if err != nil {
		return err
	}
	msg := messaging.NewContractMessage(eventID, payload, metadata)
	return r.Publisher.Publish(publicevents.TopicPatientCalledV1, msg)
}
