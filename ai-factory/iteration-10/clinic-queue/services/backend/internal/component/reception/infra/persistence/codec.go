package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	v2 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v2"
)

// NewCodec builds the eventmap-gen Codec wired with field-level envelope encryption.
func NewFieldCodec() (*Codec[*SessionCache], error) {
	custom := CustomCodecs[*SessionCache]{
		PatientRegisteredV1FullName: FieldCodec[*SessionCache, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientRegistered.full_name", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientRegistered.full_name", raw, true)
			},
		},
		PatientRegisteredV1Email: FieldCodec[*SessionCache, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientRegistered.email", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientRegistered.email", raw, true)
			},
		},
		PatientRegisteredV1Phone: FieldCodec[*SessionCache, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientRegistered.phone", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientRegistered.phone", raw, true)
			},
		},
		PatientRegisteredV1DateOfBirth: FieldCodec[*SessionCache, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientRegistered.date_of_birth", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientRegistered.date_of_birth", raw, true)
			},
		},
		PatientCheckedInV1TriageReason: FieldCodec[*SessionCache, v1.PatientCheckedIn, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.PatientCheckedIn, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientCheckedIn.triage_reason", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientCheckedIn.triage_reason", raw, true)
			},
		},
		PatientCalledV1TriageReason: FieldCodec[*SessionCache, v1.PatientCalled, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.PatientCalled, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientCalled.triage_reason", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientCalled.triage_reason", raw, true)
			},
		},
		PatientCalledV2TriageReason: FieldCodec[*SessionCache, v2.PatientCalled, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v2.PatientCalled, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.PatientCalled.triage_reason", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.PatientCalled.triage_reason", raw, true)
			},
		},
		FollowUpScheduledV1Reason: FieldCodec[*SessionCache, v1.FollowUpScheduled, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.FollowUpScheduled, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "reception.FollowUpScheduled.reason", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "reception.FollowUpScheduled.reason", raw, true)
			},
		},
		KioskCredentialIssuedV1SecretMaterial: FieldCodec[*SessionCache, v1.KioskCredentialIssued, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.KioskCredentialIssued, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopeKioskCredential, ev.CredentialID.String(), "reception.KioskCredentialIssued.secret_material", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopeKioskCredential, "reception.KioskCredentialIssued.secret_material", raw, false)
			},
		},
		KioskCredentialRotatedV1SecretMaterial: FieldCodec[*SessionCache, v1.KioskCredentialRotated, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.KioskCredentialRotated, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopeKioskCredential, ev.CredentialID.String(), "reception.KioskCredentialRotated.secret_material", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopeKioskCredential, "reception.KioskCredentialRotated.secret_material", raw, false)
			},
		},
	}
	upcasters := Upcasters{
		PatientCalledV1ToV2: func(old v1.PatientCalled) (v2.PatientCalled, error) {
			return v2.PatientCalled{
				EntryID:      old.EntryID,
				PatientID:    old.PatientID,
				Room:         old.Room,
				TriageReason: old.TriageReason,
				Priority:     "normal",
				CalledAt:     old.CalledAt,
			}, nil
		},
	}
	return NewCodec(custom, upcasters)
}

// NewBatchEventCodec wraps the generated field codec in a cqrspostgres.EventCodec with stack-scoped SessionCache.
func NewBatchEventCodec(crypto *CryptoDeps, fc *Codec[*SessionCache]) cqrspostgres.EventCodec[any] {
	return cqrspostgres.FuncEventCodec[any]{
		EncodeFunc: func(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
			sc := crypto.NewSessionCache(db)
			defer sc.Close()
			out := make([]store.Event, len(events))
			for i, ev := range events {
				se, err := fc.Encode(ctx, sc, streamType, streamID, ev)
				if err != nil {
					return nil, fmt.Errorf("reception: encode event %d: %w", i, err)
				}
				out[i] = se
			}
			return out, nil
		},
		DecodeFunc: func(ctx context.Context, db cqrspostgres.DBTX, persisted []store.PersistedEvent) ([]any, error) {
			sc := crypto.NewSessionCache(db)
			defer sc.Close()
			out := make([]any, len(persisted))
			for i, pe := range persisted {
				ev, err := fc.Decode(ctx, sc, pe)
				if err != nil {
					return nil, fmt.Errorf("reception: decode event %s: %w", pe.EventType, err)
				}
				out[i] = ev
			}
			return out, nil
		},
	}
}
