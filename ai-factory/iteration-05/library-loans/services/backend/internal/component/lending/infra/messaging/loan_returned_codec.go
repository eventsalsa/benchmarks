package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

const (
	MetadataEventID   = "event_id"
	MetadataTraceID   = "trace_id"
	MetadataEventType = "event_type"
)

type outboxMetadataContextKey struct{}

// WithOutboxMetadata injects extra metadata fields into outbound outbox messages.
func WithOutboxMetadata(ctx context.Context, metadata map[string]string) context.Context {
	if len(metadata) == 0 {
		return ctx
	}
	return context.WithValue(ctx, outboxMetadataContextKey{}, maps.Clone(metadata))
}

func outboxMetadataFromContext(ctx context.Context) map[string]string {
	metadata, _ := ctx.Value(outboxMetadataContextKey{}).(map[string]string)
	return metadata
}

// EncodeLoanReturned translates the domain event into the published v1 contract message.
func EncodeLoanReturned(ctx context.Context, ev eventsv1.LoanReturned) (*message.Message, error) {
	payload, err := json.Marshal(publiceventsv1.LoanReturnedV1{
		CopyID:     ev.CopyID,
		LoanID:     ev.LoanID,
		ReturnedBy: ev.ReturnedBy,
		Condition:  ev.Condition,
		ReturnedAt: ev.ReturnedAt,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal loan_returned v1: %w", err)
	}
	eventID := uuid.New().String()
	msg := message.NewMessage(eventID, payload)
	msg.SetContext(ctx)
	for key, value := range outboxMetadataFromContext(ctx) {
		msg.Metadata.Set(key, value)
	}
	msg.Metadata.Set(MetadataEventID, eventID)
	msg.Metadata.Set(MetadataTraceID, cqrs.TraceIDFromContext(ctx))
	msg.Metadata.Set(MetadataEventType, ev.EventName())
	return msg, nil
}
