package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	v1 "github.com/clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// NewFieldCodec builds the eventmap-gen Codec wired with field-level envelope encryption.
func NewFieldCodec() (*Codec[*SessionCache], error) {
	custom := CustomCodecs[*SessionCache]{
		ConsultationOpenedV1TriageReason: FieldCodec[*SessionCache, v1.ConsultationOpened, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.ConsultationOpened, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "consultation.ConsultationOpened.triage_reason", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "consultation.ConsultationOpened.triage_reason", raw)
			},
		},
		ConsultationRecordedV1ClinicalNotes: FieldCodec[*SessionCache, v1.ConsultationRecorded, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.ConsultationRecorded, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "consultation.ConsultationRecorded.clinical_notes", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "consultation.ConsultationRecorded.clinical_notes", raw)
			},
		},
		ConsultationRecordedV1DiagnosisSummary: FieldCodec[*SessionCache, v1.ConsultationRecorded, string]{
			Encode: func(ctx context.Context, sc *SessionCache, _, _ string, ev v1.ConsultationRecorded, val string) (json.RawMessage, error) {
				return sc.encodeField(ctx, KeyScopePatient, ev.PatientID.String(), "consultation.ConsultationRecorded.diagnosis_summary", val)
			},
			Decode: func(ctx context.Context, sc *SessionCache, _ store.PersistedEvent, raw json.RawMessage) (string, error) {
				return sc.decodeField(ctx, KeyScopePatient, "consultation.ConsultationRecorded.diagnosis_summary", raw)
			},
		},
	}
	return NewCodec(custom)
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
					return nil, fmt.Errorf("consultation: encode event %d: %w", i, err)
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
					return nil, fmt.Errorf("consultation: decode event %s: %w", pe.EventType, err)
				}
				out[i] = ev
			}
			return out, nil
		},
	}
}
