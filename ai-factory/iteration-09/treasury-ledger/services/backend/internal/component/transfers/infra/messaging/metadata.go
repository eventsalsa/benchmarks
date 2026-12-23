package messaging

import (
	"encoding/json"
	"strconv"
	"time"

	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
)

// Source-event metadata propagated onto outbound messages so dead-letter entries
// retain source positions, stream versions, timestamps, and event metadata.
const (
	MetaSourceEventID        = "eventsalsa_source_event_id"
	MetaSourceEventType      = "eventsalsa_source_event_type"
	MetaSourceEventVersion   = "eventsalsa_source_event_version"
	MetaSourceStreamType     = "eventsalsa_source_stream_type"
	MetaSourceStreamID       = "eventsalsa_source_stream_id"
	MetaSourceStreamVersion  = "eventsalsa_source_stream_version"
	MetaSourceGlobalPosition = "eventsalsa_source_global_position"
	MetaSourceEventCreatedAt = "eventsalsa_source_event_created_at"
	MetaSourceEventMetadata  = "eventsalsa_source_event_metadata"
)

// ApplySourceEventMetadata stamps a message with non-sensitive metadata from the
// persisted source event. The event payload is never copied.
func ApplySourceEventMetadata(msg *message.Message, event store.PersistedEvent) {
	if msg == nil {
		return
	}
	msg.Metadata.Set(MetaSourceEventID, event.EventID.String())
	msg.Metadata.Set(MetaSourceEventType, event.EventType)
	msg.Metadata.Set(MetaSourceEventVersion, strconv.Itoa(event.EventVersion))
	msg.Metadata.Set(MetaSourceStreamType, event.StreamType)
	msg.Metadata.Set(MetaSourceStreamID, event.StreamID)
	msg.Metadata.Set(MetaSourceStreamVersion, strconv.FormatInt(event.StreamVersion, 10))
	msg.Metadata.Set(MetaSourceGlobalPosition, strconv.FormatInt(event.GlobalPosition, 10))
	if !event.CreatedAt.IsZero() {
		msg.Metadata.Set(MetaSourceEventCreatedAt, event.CreatedAt.UTC().Format(time.RFC3339Nano))
	}
	msg.Metadata.Set(MetaSourceEventMetadata, sourceEventMetadataJSON(event.Metadata))
}

func sourceEventMetadataJSON(metadata []byte) string {
	if len(metadata) == 0 || !json.Valid(metadata) {
		return "{}"
	}
	var compacted json.RawMessage
	if err := json.Unmarshal(metadata, &compacted); err == nil {
		if encoded, err := json.Marshal(compacted); err == nil {
			return string(encoded)
		}
	}
	return string(metadata)
}
