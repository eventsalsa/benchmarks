package messaging

import (
	"context"
	"encoding/json"
	"testing"

	"eventsalsa.dev/cqrs"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

func TestEncodeLoanReturnedMetadata(t *testing.T) {
	ctx := cqrs.WithObservability(context.Background(), cqrs.Observability{TraceID: "trace-123"})
	event := eventsv1.LoanReturned{
		CopyID:     "copy-1",
		LoanID:     "loan-1",
		ReturnedBy: "patron-1",
		Condition:  "good",
		ReturnedAt: "2026-01-10T10:00:00Z",
	}
	msg, err := EncodeLoanReturned(ctx, event)
	if err != nil {
		t.Fatalf("EncodeLoanReturned: %v", err)
	}
	if msg.UUID == "" {
		t.Fatal("expected message UUID")
	}
	if got := msg.Metadata.Get(MetadataEventID); got != msg.UUID {
		t.Fatalf("event_id = %q, want %q", got, msg.UUID)
	}
	if got := msg.Metadata.Get(MetadataTraceID); got != "trace-123" {
		t.Fatalf("trace_id = %q, want trace-123", got)
	}
	if got := msg.Metadata.Get(MetadataEventType); got != "LoanReturned" {
		t.Fatalf("event_type = %q, want LoanReturned", got)
	}
	var payload publiceventsv1.LoanReturnedV1
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.CopyID != event.CopyID || payload.LoanID != event.LoanID ||
		payload.ReturnedBy != event.ReturnedBy || payload.Condition != event.Condition ||
		payload.ReturnedAt != event.ReturnedAt {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}
