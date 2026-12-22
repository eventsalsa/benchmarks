package subscribers

import (
	"context"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
)

// eventCausationContext restores TraceID and CausationID=event_id with an empty CommandID.
func eventCausationContext(msg *message.Message) context.Context {
	eventID := msg.Metadata.Get(messaging.MetaEventID)
	if eventID == "" {
		eventID = msg.Metadata.Get(messaging.MetaCausationID)
	}
	return cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
		CausationID: eventID,
	})
}
