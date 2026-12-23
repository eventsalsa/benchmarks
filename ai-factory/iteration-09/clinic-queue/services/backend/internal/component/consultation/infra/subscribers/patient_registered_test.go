package subscribers

import (
	"errors"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek/local"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func TestPatientRegisteredSubscriberUnknownKEKIsPermanent(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	keyring, err := local.NewKeyringFromMap(map[string][]byte{"present-kek": key}, "present-kek")
	if err != nil {
		t.Fatalf("local keyring: %v", err)
	}
	transit := envelope.New(keyring, aesgcm.New())
	subscriber := NewPatientRegisteredSubscriber(nil, transit)

	eventID := uuid.NewString()
	payload, err := proto.Marshal(&events.PatientRegisteredV1{
		PatientId: "p1",
		Profile: &events.SealedPayload{
			Algorithm:  events.SealedAlgorithmAESGCM,
			KekId:      "missing-kek",
			WrappedDek: []byte{1},
			Ciphertext: []byte{2},
		},
		RegisteredAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		t.Fatalf("marshal contract: %v", err)
	}
	msg := message.NewMessage(eventID, payload)
	meta := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        events.PatientRegisteredType,
		BC:          events.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     "trace-1",
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := meta.ApplyToMap(msg.Metadata); err != nil {
		t.Fatalf("apply metadata: %v", err)
	}

	handleErr := subscriber.Handle(msg)
	if handleErr == nil {
		t.Fatal("expected unknown KEK error")
	}
	if !errors.Is(handleErr, encryption.ErrKeyNotFound) {
		t.Fatalf("error = %v, want ErrKeyNotFound", handleErr)
	}
	if !failure.IsPermanent(handleErr) {
		t.Fatalf("unknown KEK error must be permanent, got %v", handleErr)
	}
	if failure.IsRetryable(handleErr) {
		t.Fatalf("unknown KEK error must not be retryable, got %v", handleErr)
	}
}

func TestSubscribersRejectMissingContractTimestampsAsPermanent(t *testing.T) {
	registeredEventID := uuid.NewString()
	registeredPayload, err := proto.Marshal(&events.PatientRegisteredV1{
		PatientId: "p1",
		Profile:   &events.SealedPayload{},
	})
	if err != nil {
		t.Fatalf("marshal registered contract: %v", err)
	}
	registeredMsg := contractTestMessage(t, registeredEventID, events.PatientRegisteredType, registeredPayload)
	registeredErr := NewPatientRegisteredSubscriber(nil, nil).Handle(registeredMsg)
	if registeredErr == nil || !failure.IsPermanent(registeredErr) || failure.IsRetryable(registeredErr) ||
		!strings.Contains(registeredErr.Error(), "registered_at") {
		t.Fatalf("missing registered_at error = %v, want permanent registered_at error", registeredErr)
	}

	erasedEventID := uuid.NewString()
	erasedPayload, err := proto.Marshal(&events.PatientErasedV1{PatientId: "p1"})
	if err != nil {
		t.Fatalf("marshal erased contract: %v", err)
	}
	erasedMsg := contractTestMessage(t, erasedEventID, events.PatientErasedType, erasedPayload)
	erasedErr := NewPatientErasedSubscriber(nil).Handle(erasedMsg)
	if erasedErr == nil || !failure.IsPermanent(erasedErr) || failure.IsRetryable(erasedErr) ||
		!strings.Contains(erasedErr.Error(), "erased_at") {
		t.Fatalf("missing erased_at error = %v, want permanent erased_at error", erasedErr)
	}
}

func contractTestMessage(t *testing.T, eventID, contractType string, payload []byte) *message.Message {
	t.Helper()
	msg := message.NewMessage(eventID, payload)
	meta := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        contractType,
		BC:          events.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     "trace-1",
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := meta.ApplyToMap(msg.Metadata); err != nil {
		t.Fatalf("apply metadata: %v", err)
	}
	return msg
}
