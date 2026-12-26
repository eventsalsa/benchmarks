package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	v1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

func fieldAAD(patientID, fieldName string) []byte {
	return []byte("consultations:" + patientID + ":" + fieldName)
}

// EventCodec implements cqrspostgres.EventCodec[any] with field-level envelope encryption
// keyed by patient_id (by: patient_id).
type EventCodec struct {
	codec    *Codec[FieldDep]
	keyStore *encryptionpg.Store
	env      *envelope.Envelope
}

// NewEventCodec constructs the encrypted consultations EventCodec.
func NewEventCodec(keyStore *encryptionpg.Store, env *envelope.Envelope) (*EventCodec, error) {
	custom := CustomCodecs[FieldDep]{
		ConsultationNotesRecordedV1Notes: FieldCodec[FieldDep, v1.ConsultationNotesRecorded, string]{
			Encode: func(ctx context.Context, dep FieldDep, _, _ string, ev v1.ConsultationNotesRecorded, val string) (json.RawMessage, error) {
				pid := ev.PatientID.String()
				return EncodeEncryptedString(ctx, dep, pid, val, fieldAAD(pid, "notes"))
			},
			Decode: func(ctx context.Context, dep FieldDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				pid, err := extractPatientIDFromPayload(pe.Payload)
				if err != nil {
					return "", err
				}
				return DecodeEncryptedString(ctx, dep, pid, raw, fieldAAD(pid, "notes"))
			},
		},
		ConsultationOutcomeRecordedV1Summary: FieldCodec[FieldDep, v1.ConsultationOutcomeRecorded, string]{
			Encode: func(ctx context.Context, dep FieldDep, _, _ string, ev v1.ConsultationOutcomeRecorded, val string) (json.RawMessage, error) {
				pid := ev.PatientID.String()
				return EncodeEncryptedString(ctx, dep, pid, val, fieldAAD(pid, "summary"))
			},
			Decode: func(ctx context.Context, dep FieldDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				pid, err := extractPatientIDFromPayload(pe.Payload)
				if err != nil {
					return "", err
				}
				return DecodeEncryptedString(ctx, dep, pid, raw, fieldAAD(pid, "summary"))
			},
		},
	}
	c, err := NewCodec(custom)
	if err != nil {
		return nil, err
	}
	return &EventCodec{
		codec:    c,
		keyStore: keyStore,
		env:      env,
	}, nil
}

func extractPatientIDFromPayload(payload []byte) (string, error) {
	var envelope struct {
		PatientID string `json:"patient_id"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return "", fmt.Errorf("extract patient_id: %w", err)
	}
	if envelope.PatientID == "" {
		return "", fmt.Errorf("missing patient_id in event payload")
	}
	return envelope.PatientID, nil
}

// Encode encrypts and encodes a batch of domain events using the explicit DBTX.
func (e *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(e.keyStore, e.env)
	defer sessions.Close()
	dep := FieldDep{DB: db, Sessions: sessions}
	out := make([]store.Event, 0, len(events))
	for _, ev := range events {
		se, err := e.codec.Encode(ctx, dep, streamType, streamID, ev)
		if err != nil {
			return nil, fmt.Errorf("encode consultations event %T: %w", ev, err)
		}
		out = append(out, se)
	}
	return out, nil
}

// Decode decodes and decrypts a batch of persisted events using the explicit DBTX.
func (e *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(e.keyStore, e.env)
	defer sessions.Close()
	dep := FieldDep{DB: db, Sessions: sessions}
	out := make([]any, 0, len(events))
	for _, pe := range events {
		ev, err := e.codec.Decode(ctx, dep, pe)
		if err != nil {
			return nil, fmt.Errorf("decode consultations event %s: %w", pe.EventType, err)
		}
		out = append(out, ev)
	}
	return out, nil
}

// InnerCodec returns the underlying generated *Codec[FieldDep].
func (e *EventCodec) InnerCodec() *Codec[FieldDep] {
	return e.codec
}

// KeyStore returns the encryption key store.
func (e *EventCodec) KeyStore() *encryptionpg.Store {
	return e.keyStore
}

// Envelope returns the envelope encryptor.
func (e *EventCodec) Envelope() *envelope.Envelope {
	return e.env
}
