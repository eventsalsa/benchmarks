package messaging

import (
	"testing"

	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/message"
)

var _ watermillsql.SchemaAdapter = NewPgxJSONSchema()

func TestPgxJSONSchemaInsertQueryUsesStringJSONArgs(t *testing.T) {
	adapter := NewPgxJSONSchema()
	msg := message.NewMessage("msg-1", []byte(`{"copy_id":"copy-1"}`))
	msg.Metadata.Set("event_type", "LoanReturned")

	query, err := adapter.InsertQuery(watermillsql.InsertQueryParams{
		Topic: OutboxTopic,
		Msgs:  message.Messages{msg},
	})
	if err != nil {
		t.Fatalf("InsertQuery: %v", err)
	}
	if len(query.Args) != 3 {
		t.Fatalf("expected 3 args, got %d: %#v", len(query.Args), query.Args)
	}
	if query.Args[0] != "msg-1" {
		t.Fatalf("unexpected uuid arg: %#v", query.Args[0])
	}
	payload, ok := query.Args[1].(string)
	if !ok || payload != `{"copy_id":"copy-1"}` {
		t.Fatalf("payload arg must be string, got %T %#v", query.Args[1], query.Args[1])
	}
	metadata, ok := query.Args[2].(string)
	if !ok || metadata != `{"event_type":"LoanReturned"}` {
		t.Fatalf("metadata arg must be string, got %T %#v", query.Args[2], query.Args[2])
	}
}
