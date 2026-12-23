package subscribers

import (
	"fmt"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/types/known/timestamppb"

	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func parseContractMetadata(msg *message.Message, expectedType string) (messaging.Envelope, error) {
	meta, err := messaging.ParseFromMap(msg.Metadata)
	if err != nil {
		return messaging.Envelope{}, failure.Permanent(fmt.Errorf("invalid message metadata: %w", err))
	}
	if meta.Kind != messaging.KindEvent || meta.Scope != messaging.ScopeContract ||
		meta.Type != expectedType || meta.BC != events.ProducerBC ||
		meta.ContentType != messaging.ContentTypeProtobuf ||
		meta.Encryption != messaging.EncryptionNone || meta.EventID == "" {
		return messaging.Envelope{}, failure.Permanent(fmt.Errorf("unexpected contract metadata for %q", expectedType))
	}
	if msg.UUID != "" && msg.UUID != meta.EventID {
		return messaging.Envelope{}, failure.Permanent(fmt.Errorf("message uuid does not match event id"))
	}
	return meta, nil
}

func contractTimestamp(ts *timestamppb.Timestamp, field string) (time.Time, error) {
	if ts == nil || !ts.IsValid() {
		return time.Time{}, failure.Permanent(fmt.Errorf("contract missing or invalid %s", field))
	}
	return ts.AsTime().UTC(), nil
}
