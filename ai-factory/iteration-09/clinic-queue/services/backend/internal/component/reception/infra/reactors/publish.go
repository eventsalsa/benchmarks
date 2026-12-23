package reactors

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/envelope"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func publishContract(ctx context.Context, publisher message.Publisher, topic, contractType, eventID, traceID string, payload []byte) error {
	msg := message.NewMessage(eventID, payload)
	msg.SetContext(ctx)
	envelopeMeta := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        contractType,
		BC:          events.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := envelopeMeta.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply message metadata: %w", err)
	}
	if err := publisher.Publish(topic, msg); err != nil {
		return fmt.Errorf("publish %s: %w", contractType, err)
	}
	return nil
}

func sealedRegisteredPayload(ctx context.Context, transit *envelope.Envelope, eventID, patientID, fullName, dateOfBirth, email, phone string, registeredAt time.Time) ([]byte, error) {
	profileBytes, err := proto.Marshal(&events.PatientProfileV1{
		FullName:    fullName,
		DateOfBirth: dateOfBirth,
		Email:       email,
		Phone:       phone,
	})
	if err != nil {
		return nil, err
	}
	aad, err := messaging.BuildAAD(eventID, events.PatientRegisteredType, events.ProducerBC)
	if err != nil {
		return nil, err
	}
	blob, err := transit.Seal(ctx, profileBytes, aad)
	if err != nil {
		return nil, err
	}
	registered := &events.PatientRegisteredV1{
		PatientId: patientID,
		Profile: &events.SealedPayload{
			Algorithm:  events.SealedAlgorithmAESGCM,
			KekId:      blob.KEKID,
			WrappedDek: blob.WrappedDEK,
			Ciphertext: blob.Ciphertext,
		},
	}
	if !registeredAt.IsZero() {
		registered.RegisteredAt = timestamppb.New(registeredAt)
	}
	return proto.Marshal(registered)
}

func erasedPayload(ctx context.Context, patientID string, erasedAt time.Time) ([]byte, error) {
	_ = ctx
	erased := &events.PatientErasedV1{PatientId: patientID}
	if !erasedAt.IsZero() {
		erased.ErasedAt = timestamppb.New(erasedAt)
	}
	return proto.Marshal(erased)
}
