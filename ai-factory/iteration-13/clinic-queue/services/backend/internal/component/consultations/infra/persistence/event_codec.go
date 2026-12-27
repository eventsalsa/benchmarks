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

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
)

// EventCodec implements cqrspostgres.EventCodec[any] with per-batch SessionCache
// and field-level envelope encryption scoped by patient_id.
type EventCodec struct {
	codec    *Codec[concrypto.CodecDeps]
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.EventCodec[any] = (*EventCodec)(nil)

// NewEventCodec constructs consultations' EventCodec.
func NewEventCodec(env *envelope.Envelope, keyStore *encpostgres.Store) (*EventCodec, error) {
	c, err := NewCodec(CustomCodecs[concrypto.CodecDeps]{
		PatientProfileRecordedV1FullName: FieldCodec[concrypto.CodecDeps, eventsv1.PatientProfileRecorded, string]{
			Encode: func(ctx context.Context, d concrypto.CodecDeps, _ string, _ string, ev eventsv1.PatientProfileRecorded, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(ev.PatientID, "PatientProfileRecorded.full_name", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.EncodeErasableJSON(ctx, d, ev.PatientID, val, aad)
			},
			Decode: func(ctx context.Context, d concrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, "PatientProfileRecorded.full_name", SchemaName)
				if err != nil {
					return "", err
				}
				return concrypto.DecodeErasableJSON(ctx, d, pe.StreamID, raw, aad)
			},
		},
		PatientProfileRecordedV1DateOfBirth: FieldCodec[concrypto.CodecDeps, eventsv1.PatientProfileRecorded, string]{
			Encode: func(ctx context.Context, d concrypto.CodecDeps, _ string, _ string, ev eventsv1.PatientProfileRecorded, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(ev.PatientID, "PatientProfileRecorded.date_of_birth", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.EncodeErasableJSON(ctx, d, ev.PatientID, val, aad)
			},
			Decode: func(ctx context.Context, d concrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, "PatientProfileRecorded.date_of_birth", SchemaName)
				if err != nil {
					return "", err
				}
				return concrypto.DecodeErasableJSON(ctx, d, pe.StreamID, raw, aad)
			},
		},
		ConsultationNotesRecordedV1ClinicalNotes: FieldCodec[concrypto.CodecDeps, eventsv1.ConsultationNotesRecorded, string]{
			Encode: func(ctx context.Context, d concrypto.CodecDeps, _ string, _ string, ev eventsv1.ConsultationNotesRecorded, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(ev.PatientID, "ConsultationNotesRecorded.clinical_notes", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.EncodeErasableJSON(ctx, d, ev.PatientID, val, aad)
			},
			Decode: func(ctx context.Context, d concrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				patientID, err := extractPatientID(pe.Payload)
				if err != nil {
					return "", err
				}
				aad, err := messaging.BuildAAD(patientID, "ConsultationNotesRecorded.clinical_notes", SchemaName)
				if err != nil {
					return "", err
				}
				return concrypto.DecodeErasableJSON(ctx, d, patientID, raw, aad)
			},
		},
		ConsultationNotesRecordedV1OutcomeSummary: FieldCodec[concrypto.CodecDeps, eventsv1.ConsultationNotesRecorded, *string]{
			Encode: func(ctx context.Context, d concrypto.CodecDeps, _ string, _ string, ev eventsv1.ConsultationNotesRecorded, val *string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(ev.PatientID, "ConsultationNotesRecorded.outcome_summary", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.EncodeOptionalErasableJSON(ctx, d, ev.PatientID, val, aad)
			},
			Decode: func(ctx context.Context, d concrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (*string, error) {
				patientID, err := extractPatientID(pe.Payload)
				if err != nil {
					return nil, err
				}
				aad, err := messaging.BuildAAD(patientID, "ConsultationNotesRecorded.outcome_summary", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.DecodeOptionalErasableJSON(ctx, d, patientID, raw, aad)
			},
		},
		ConsultationCompletedV2ReferralNotes: FieldCodec[concrypto.CodecDeps, eventsv2.ConsultationCompleted, *string]{
			Encode: func(ctx context.Context, d concrypto.CodecDeps, _ string, _ string, ev eventsv2.ConsultationCompleted, val *string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(ev.PatientID, "ConsultationCompleted.referral_notes", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.EncodeOptionalErasableJSON(ctx, d, ev.PatientID, val, aad)
			},
			Decode: func(ctx context.Context, d concrypto.CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (*string, error) {
				patientID, err := extractPatientID(pe.Payload)
				if err != nil {
					return nil, err
				}
				aad, err := messaging.BuildAAD(patientID, "ConsultationCompleted.referral_notes", SchemaName)
				if err != nil {
					return nil, err
				}
				return concrypto.DecodeOptionalErasableJSON(ctx, d, patientID, raw, aad)
			},
		},
	}, Upcasters{
		ConsultationOpenedV1ToV2: func(ev eventsv1.ConsultationOpened) (eventsv2.ConsultationOpened, error) {
			// NEVER fabricate "normal" when upcasting historical v1 events.
			return eventsv2.ConsultationOpened{
				ConsultationID: ev.ConsultationID,
				QueueID:        ev.QueueID,
				EntryID:        ev.EntryID,
				PatientID:      ev.PatientID,
				TicketNumber:   ev.TicketNumber,
				RoomCode:       ev.RoomCode,
				TriagePriority: nil,
				OpenedAt:       ev.OpenedAt,
			}, nil
		},
		ConsultationCompletedV1ToV2: func(ev eventsv1.ConsultationCompleted) (eventsv2.ConsultationCompleted, error) {
			return eventsv2.ConsultationCompleted{
				ConsultationID:    ev.ConsultationID,
				QueueID:           ev.QueueID,
				EntryID:           ev.EntryID,
				PatientID:         ev.PatientID,
				OutcomeCode:       ev.OutcomeCode,
				ReferralSpecialty: nil,
				ReferralNotes:     nil,
				CompletedAt:       ev.CompletedAt,
			}, nil
		},
	})
	if err != nil {
		return nil, fmt.Errorf("init consultations event codec: %w", err)
	}
	return &EventCodec{codec: c, env: env, keyStore: keyStore}, nil
}

func extractPatientID(payload []byte) (string, error) {
	var partial struct {
		PatientID string `json:"patient_id"`
	}
	if err := json.Unmarshal(payload, &partial); err != nil {
		return "", fmt.Errorf("extract patient_id from event payload: %w", err)
	}
	if partial.PatientID == "" {
		return "", fmt.Errorf("missing patient_id in consultation event payload")
	}
	return partial.PatientID, nil
}

// Encode serializes domain events into store.Event records using a stack-scoped SessionCache.
func (ec *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := concrypto.NewSessionCache(ec.env)
	defer sessions.Close()
	deps := concrypto.CodecDeps{DBTX: db, KeyStore: ec.keyStore, Sessions: sessions}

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
			return nil, fmt.Errorf("encode consultations event %d: %w", i, err)
		}
		out[i] = se
	}
	return out, nil
}

// Decode deserializes persisted events into concrete domain events using a stack-scoped SessionCache.
func (ec *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := concrypto.NewSessionCache(ec.env)
	defer sessions.Close()
	deps := concrypto.CodecDeps{DBTX: db, KeyStore: ec.keyStore, Sessions: sessions}

	out := make([]any, len(events))
	for i := range events {
		ev, err := ec.codec.Decode(ctx, deps, events[i])
		if err != nil {
			return nil, fmt.Errorf("decode consultations event %s: %w", events[i].EventType, err)
		}
		out[i] = ev
	}
	return out, nil
}

// DecodeSingle decodes one persisted event using a fresh SessionCache.
func (ec *EventCodec) DecodeSingle(ctx context.Context, db cqrspostgres.DBTX, pe store.PersistedEvent) (any, error) { //nolint:gocritic // hugeParam: matches store.PersistedEvent
	sessions := concrypto.NewSessionCache(ec.env)
	defer sessions.Close()
	deps := concrypto.CodecDeps{DBTX: db, KeyStore: ec.keyStore, Sessions: sessions}
	return ec.codec.Decode(ctx, deps, pe)
}
