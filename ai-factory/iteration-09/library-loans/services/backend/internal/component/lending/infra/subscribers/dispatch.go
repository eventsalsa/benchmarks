package subscribers

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
)

func decodeEvent[T any](msg *message.Message, eventName string) (T, error) {
	var event T
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return event, fmt.Errorf("%w: decode %s: %v", ErrPermanent, eventName, err)
	}
	return event, nil
}

func dispatchPolicyCommand(msg *message.Message, bus *command.Bus, cmd any) error {
	ctx := restoreObservability(msg.Context(), msg.Metadata)
	return bus.Dispatch(ctx, cmd)
}

func restoreObservability(ctx context.Context, meta map[string]string) context.Context {
	return cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     meta[messaging.MetaTraceID],
		CausationID: meta[messaging.MetaEventID],
		CommandID:   "",
	})
}
