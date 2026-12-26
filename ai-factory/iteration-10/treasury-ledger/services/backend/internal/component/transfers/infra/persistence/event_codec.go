package persistence

import (
	"context"
	"fmt"

	"eventsalsa.dev/cqrs"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
)

// NewEventCodec returns a batch EventCodec backed by the generated eventmap-gen Codec
// and explicit-DBTX envelope encryption with stack-scoped SessionCache cleanup.
func NewEventCodec(codec *Codec[CryptoDep], env *envelope.Envelope, keyStore *encpostgres.Store) cqrspostgres.EventCodec[any] {
	return cqrspostgres.FuncEventCodec[any]{
		EncodeFunc: func(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
			sessions := NewSessionCache(env, keyStore)
			defer sessions.Close()
			dep := CryptoDep{DB: db, Sessions: sessions}

			var opts []Option
			if obs, ok := cqrs.ObservabilityFromContext(ctx); ok {
				if obs.TraceID != "" {
					opts = append(opts, WithTraceID(obs.TraceID))
				}
				if obs.CommandID != "" {
					opts = append(opts, WithCausationID(obs.CommandID))
				}
			}

			out := make([]store.Event, 0, len(events))
			for _, ev := range events {
				se, err := codec.Encode(ctx, dep, streamType, streamID, ev, opts...)
				if err != nil {
					return nil, fmt.Errorf("encode transfer event %T: %w", ev, err)
				}
				out = append(out, se)
			}
			return out, nil
		},
		DecodeFunc: func(ctx context.Context, db cqrspostgres.DBTX, persisted []store.PersistedEvent) ([]any, error) {
			sessions := NewSessionCache(env, keyStore)
			defer sessions.Close()
			dep := CryptoDep{DB: db, Sessions: sessions}

			out := make([]any, 0, len(persisted))
			for _, pe := range persisted {
				ev, err := codec.Decode(ctx, dep, pe)
				if err != nil {
					return nil, fmt.Errorf("decode transfer event %s: %w", pe.EventType, err)
				}
				out = append(out, ev)
			}
			return out, nil
		},
	}
}
