//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek/local"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"clinicqueue.dev/backend/internal/bootstrap"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func publishRawContract(t *testing.T, env *testEnv, topic, contractType, eventID string, payload []byte) {
	t.Helper()
	msg := message.NewMessage(eventID, payload)
	meta := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        contractType,
		BC:          events.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     "raw-" + eventID,
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := meta.ApplyToMap(msg.Metadata); err != nil {
		t.Fatalf("apply contract metadata: %v", err)
	}
	if err := env.app.RawPublisher().Publish(topic, msg); err != nil {
		t.Fatalf("publish raw contract %s: %v", contractType, err)
	}
}

func erasedContractPayload(t *testing.T, patientID string, erasedAt time.Time) []byte {
	t.Helper()
	payload, err := proto.Marshal(&events.PatientErasedV1{
		PatientId: patientID,
		ErasedAt:  timestamppb.New(erasedAt),
	})
	if err != nil {
		t.Fatalf("marshal erased contract: %v", err)
	}
	return payload
}

func sealedRegistrationContractPayload(t *testing.T, cfg bootstrap.Config, eventID, patientID, fullName, dob, email, phone string) []byte {
	t.Helper()
	return sealedRegistrationContractPayloadWithKey(t, cfg.TransitKEKID, cfg.TransitMasterKey, eventID, patientID, fullName, dob, email, phone)
}

func sealedRegistrationContractPayloadWithKey(t *testing.T, kekID string, masterKey []byte, eventID, patientID, fullName, dob, email, phone string) []byte {
	t.Helper()
	return sealedRegistrationContractPayloadWithKeyAndTimestamp(
		t, kekID, masterKey, eventID, patientID, fullName, dob, email, phone, timestamppb.New(time.Now().UTC()),
	)
}

func sealedRegistrationContractPayloadWithoutTimestamp(t *testing.T, cfg bootstrap.Config, eventID, patientID, fullName, dob, email, phone string) []byte {
	t.Helper()
	return sealedRegistrationContractPayloadWithKeyAndTimestamp(
		t, cfg.TransitKEKID, cfg.TransitMasterKey, eventID, patientID, fullName, dob, email, phone, nil,
	)
}

func sealedRegistrationContractPayloadWithKeyAndTimestamp(
	t *testing.T,
	kekID string,
	masterKey []byte,
	eventID, patientID, fullName, dob, email, phone string,
	registeredAt *timestamppb.Timestamp,
) []byte {
	t.Helper()
	keyring, err := local.NewKeyringFromMap(map[string][]byte{kekID: masterKey}, kekID)
	if err != nil {
		t.Fatalf("transit keyring: %v", err)
	}
	transit := envelope.New(keyring, aesgcm.New())
	profileBytes, err := proto.Marshal(&events.PatientProfileV1{
		FullName: fullName, DateOfBirth: dob, Email: email, Phone: phone,
	})
	if err != nil {
		t.Fatalf("marshal profile: %v", err)
	}
	aad, err := messaging.BuildAAD(eventID, events.PatientRegisteredType, events.ProducerBC)
	if err != nil {
		t.Fatalf("build aad: %v", err)
	}
	blob, err := transit.Seal(context.Background(), profileBytes, aad)
	if err != nil {
		t.Fatalf("seal profile: %v", err)
	}
	payload, err := proto.Marshal(&events.PatientRegisteredV1{
		PatientId: patientID,
		Profile: &events.SealedPayload{
			Algorithm:  events.SealedAlgorithmAESGCM,
			KekId:      blob.KEKID,
			WrappedDek: blob.WrappedDEK,
			Ciphertext: blob.Ciphertext,
		},
		RegisteredAt: registeredAt,
	})
	if err != nil {
		t.Fatalf("marshal registered contract: %v", err)
	}
	return payload
}
