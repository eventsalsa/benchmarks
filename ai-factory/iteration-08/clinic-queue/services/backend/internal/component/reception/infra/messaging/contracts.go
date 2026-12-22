package messaging

import (
	"fmt"

	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"

	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

// BuildContractAAD computes topic-independent AAD for a reception contract.
func BuildContractAAD(eventID, contractType string) ([]byte, error) {
	return messaging.BuildAAD(eventID, contractType, publicevents.ProducerBC)
}

// NewContractMetadata builds canonical Protobuf event metadata with outer encryption set to none.
func NewContractMetadata(contractType, eventID, traceID, causationID string) (message.Metadata, error) {
	metadata := map[string]string{}
	envelope := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        contractType,
		BC:          publicevents.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: causationID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := envelope.ApplyToMap(metadata); err != nil {
		return nil, fmt.Errorf("apply contract metadata: %w", err)
	}
	return message.Metadata(metadata), nil
}

// NewContractMessage wraps serialized Protobuf bytes in a Watermill message with the event UUID.
func NewContractMessage(eventID string, payload []byte, metadata message.Metadata) *message.Message {
	msg := message.NewMessage(eventID, payload)
	msg.Metadata = metadata
	return msg
}
