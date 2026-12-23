package messaging

import "strings"

const (
	// OutboxTable is the transactional outbox table in the transfers schema.
	OutboxTable = "transfers.outbox_messages"
	// OutboxOffsetsTable is the forwarder offset table in the transfers schema.
	OutboxOffsetsTable = "transfers.outbox_offsets"
)

// SanitizeTopic converts a versioned topic name into a PostgreSQL table suffix.
func SanitizeTopic(topic string) string {
	var b strings.Builder
	for _, r := range topic {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// MessagesTableName returns the schema-qualified Watermill queue table for a topic.
func MessagesTableName(schema, topic string) string {
	return schema + ".messages_" + SanitizeTopic(topic)
}

// OffsetsTableName returns the schema-qualified Watermill offsets table for a topic.
func OffsetsTableName(schema, topic string) string {
	return schema + ".offsets_" + SanitizeTopic(topic)
}
