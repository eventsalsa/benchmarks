package reactors

import (
	"context"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
)

const boundedContext = "lending"

func stampContractEnvelope(
	ctx context.Context,
	topic string,
	eventID string,
	mode messaging.EncryptionMode,
	encryptionHeader messaging.EncryptionHeader,
) (map[string]string, error) {
	meta := make(map[string]string)
	envelope := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        topic,
		BC:          boundedContext,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     cqrs.TraceIDFromContext(ctx),
		CausationID: cqrs.CommandIDFromContext(ctx),
		EventID:     eventID,
		Encryption:  mode,
		Enc:         encryptionHeader,
	}
	if err := envelope.ApplyToMap(meta); err != nil {
		return nil, err
	}
	return meta, nil
}
