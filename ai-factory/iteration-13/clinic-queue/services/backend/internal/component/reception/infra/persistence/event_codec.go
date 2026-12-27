package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
)

// EventCodec implements cqrspostgres.EventCodec[any] with per-batch SessionCache
// and field-level envelope encryption for PatientRegistered PII.
type EventCodec struct {
	codec    *Codec[reccrypto.CodecDeps]
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.EventCodec[any] = (*EventCodec)(nil)

// NewEventCodec constructs reception's EventCodec.
func NewEventCodec(env *envelope.Envelope, keyStore *encpostgres.Store) (*EventCodec, error) {
	encField := func(ctx context.Context, d reccrypto.CodecDeps, _ string, streamID string, ev eventsv1.PatientRegistered, field, val string) (json.RawMessage, error) {
		aad, err := messaging.BuildAAD(ev.PatientID, "PatientRegistered."+field, SchemaName)
		if err != nil {
			return nil, err
		}
		return reccrypto.EncodeErasableJSON(ctx, d, streamID, val, aad)
	}
	decField := func(ctx context.Context, d reccrypto.CodecDeps, pe store.PersistedEvent, field string, raw json.RawMessage) (string, error) {
		aad, err := messaging.BuildAAD(pe.StreamID, "PatientRegistered."+field, SchemaName)
		if err != nil {
			return "", err
		}
		return reccrypto.DecodeErasableJSON(ctx, d, pe.StreamID, raw, aad)
	}

	c, err := NewCodec(CustomCodecs[reccrypto.CodecDeps]{
		PatientRegisteredV1FullName: FieldCodec[reccrypto.CodecDeps, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, d reccrypto.CodecDeps, st, sid string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return encField(ctx, d, st, sid, ev, "full_name", val)
			},
			Decode: func(ctx context.Context, d reccrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decField(ctx, d, pe, "full_name", raw)
			},
		},
		PatientRegisteredV1Email: FieldCodec[reccrypto.CodecDeps, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, d reccrypto.CodecDeps, st, sid string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return encField(ctx, d, st, sid, ev, "email", val)
			},
			Decode: func(ctx context.Context, d reccrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decField(ctx, d, pe, "email", raw)
			},
		},
		PatientRegisteredV1Phone: FieldCodec[reccrypto.CodecDeps, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, d reccrypto.CodecDeps, st, sid string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return encField(ctx, d, st, sid, ev, "phone", val)
			},
			Decode: func(ctx context.Context, d reccrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decField(ctx, d, pe, "phone", raw)
			},
		},
		PatientRegisteredV1DateOfBirth: FieldCodec[reccrypto.CodecDeps, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, d reccrypto.CodecDeps, st, sid string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return encField(ctx, d, st, sid, ev, "date_of_birth", val)
			},
			Decode: func(ctx context.Context, d reccrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decField(ctx, d, pe, "date_of_birth", raw)
			},
		},
	}, Upcasters{
		QueueEntryCalledV1ToV2: func(ev eventsv1.QueueEntryCalled) (eventsv2.QueueEntryCalled, error) {
			// NEVER fabricate "normal" when upcasting historical v1 events.
			return eventsv2.QueueEntryCalled{
				QueueID:      ev.QueueID,
				EntryID:      ev.EntryID,
				PatientID:    ev.PatientID,
				TicketNumber: ev.TicketNumber,
				RoomCode:     ev.RoomCode,
				Priority:     nil,
				CalledAt:     ev.CalledAt,
			}, nil
		},
		QueueEntryCompletedV1ToV2: func(ev eventsv1.QueueEntryCompleted) (eventsv2.QueueEntryCompleted, error) {
			return eventsv2.QueueEntryCompleted{
				QueueID:           ev.QueueID,
				EntryID:           ev.EntryID,
				PatientID:         ev.PatientID,
				TicketNumber:      ev.TicketNumber,
				ReferralRequested: false,
				ReferralSpecialty: nil,
				CompletedAt:       ev.CompletedAt,
			}, nil
		},
	})
	if err != nil {
		return nil, fmt.Errorf("init reception event codec: %w", err)
	}
	return &EventCodec{codec: c, env: env, keyStore: keyStore}, nil
}

// Encode serializes domain events into store.Event records using a stack-scoped SessionCache.
func (ec *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := reccrypto.NewSessionCache(ec.env)
	defer sessions.Close()
	deps := reccrypto.CodecDeps{DBTX: db, KeyStore: ec.keyStore, Sessions: sessions}

	obs, hasObs := cqrs.ObservabilityFromContext(ctx)
	var opts []Option
	if hasObs {
		if obs.TraceID != "" {
			opts = append(opts, WithTraceID(obs.TraceID))
		}
		// An emitted event's direct cause is the CommandID that produced it.
		causationID := obs.CommandID
		if causationID == "" {
			causationID = obs.CausationID
		}
		if causationID != "" {
			opts = append(opts, WithCausationID(causationID))
		}
	}

	out := make([]store.Event, len(events))
	for i, ev := range events {
		se, err := ec.codec.Encode(ctx, deps, streamType, streamID, ev, opts...)
		if err != nil {
			return nil, fmt.Errorf("encode reception event %d: %w", i, err)
		}
		out[i] = se
	}
	return out, nil
}

// Decode deserializes persisted events into concrete domain events using a stack-scoped SessionCache.
func (ec *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := reccrypto.NewSessionCache(ec.env)
	defer sessions.Close()
	deps := reccrypto.CodecDeps{DBTX: db, KeyStore: ec.keyStore, Sessions: sessions}

	out := make([]any, len(events))
	for i := range events {
		ev, err := ec.codec.Decode(ctx, deps, events[i])
		if err != nil {
			return nil, fmt.Errorf("decode reception event %s: %w", events[i].EventType, err)
		}
		out[i] = ev
	}
	return out, nil
}

// DecodeSingle decodes one persisted event using a fresh SessionCache (used by inline projections / relays).
func (ec *EventCodec) DecodeSingle(ctx context.Context, db cqrspostgres.DBTX, pe store.PersistedEvent) (any, error) { //nolint:gocritic // hugeParam: matches store.PersistedEvent
	sessions := reccrypto.NewSessionCache(ec.env)
	defer sessions.Close()
	deps := reccrypto.CodecDeps{DBTX: db, KeyStore: ec.keyStore, Sessions: sessions}
	return ec.codec.Decode(ctx, deps, pe)
}
