package messaging

import (
	"testing"

	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/message"
)

func TestOutboxSchemaAdapterPinsTablesAndAdaptsMetadata(t *testing.T) {
	t.Parallel()

	schema := NewOutboxSchemaAdapter()
	if got := schema.MessagesTable("any-topic"); got != OutboxMessagesTable {
		t.Fatalf("MessagesTable = %q, want %q", got, OutboxMessagesTable)
	}
	if got := schema.PayloadColumnType("any-topic"); got != "BYTEA" {
		t.Fatalf("PayloadColumnType = %q, want BYTEA", got)
	}

	msg := message.NewMessage("uuid-1", []byte(`{"payout_id":"payout-exp-1"}`))
	msg.Metadata.Set("eventsalsa_type", "PrepareBankSubmission")
	query, err := schema.InsertQuery(watermillsql.InsertQueryParams{
		Topic: "any-topic",
		Msgs:  message.Messages{msg},
	})
	if err != nil {
		t.Fatalf("InsertQuery: %v", err)
	}
	if len(query.Args) != 3 {
		t.Fatalf("InsertQuery args = %d, want 3", len(query.Args))
	}
	if _, ok := query.Args[2].(string); !ok {
		t.Fatalf("metadata arg type = %T, want string", query.Args[2])
	}

	offsets := NewOutboxOffsetsAdapter()
	if got := offsets.MessagesOffsetsTable("any-topic"); got != OutboxOffsetsTable {
		t.Fatalf("MessagesOffsetsTable = %q, want %q", got, OutboxOffsetsTable)
	}
}
