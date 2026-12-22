package messaging

import (
	"context"
	"encoding/json"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs/messaging"
)

// NewOutboxCommandMessage marshals a command payload and stamps canonical messaging metadata.
func NewOutboxCommandMessage(
	ctx context.Context,
	commandType string,
	payload any,
	traceID string,
	causationID string,
) (*message.Message, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	msg := message.NewMessage(watermill.NewUUID(), encoded)
	msg.SetContext(context.WithoutCancel(ctx))
	envelope := messaging.Envelope{
		Kind:        messaging.KindCommand,
		Scope:       messaging.ScopeInternal,
		Type:        commandType,
		BC:          "payouts",
		ContentType: messaging.ContentTypeJSON,
		TraceID:     traceID,
		CausationID: causationID,
		EventID:     causationID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := envelope.ApplyToMap(msg.Metadata); err != nil {
		return nil, err
	}
	return msg, nil
}
