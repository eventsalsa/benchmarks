package persistence

import (
	"context"

	"eventsalsa.dev/cqrs"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

// NewEventCodec returns a batch EventCodec backed by the generated ledger eventmap-gen functions.
func NewEventCodec() cqrspostgres.EventCodec[any] {
	return cqrspostgres.FuncEventCodec[any]{
		EncodeFunc: func(ctx context.Context, _ cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
			var opts []Option
			if obs, ok := cqrs.ObservabilityFromContext(ctx); ok {
				if obs.TraceID != "" {
					opts = append(opts, WithTraceID(obs.TraceID))
				}
				if obs.CommandID != "" {
					opts = append(opts, WithCausationID(obs.CommandID))
				}
			}
			return ToESEvents(streamType, streamID, events, opts...)
		},
		DecodeFunc: func(_ context.Context, _ cqrspostgres.DBTX, persisted []store.PersistedEvent) ([]any, error) {
			return FromESEvents[any](persisted)
		},
	}
}
