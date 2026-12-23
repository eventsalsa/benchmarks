package persistence

import (
	"context"
	"encoding/json"
	"errors"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

const PatientKeyScope = "consultation.patient"

type sessionKey struct {
	subject string
	version int
}

type CodecDeps struct {
	DB       postgres.DBTX
	env      *envelope.Envelope
	keyStore *encryptionpostgres.Store
	scope    string
	keys     map[string]*encryption.EncryptedKey
	sessions map[sessionKey]*envelope.Session
}

func newCodecDeps(db postgres.DBTX, env *envelope.Envelope, keyStore *encryptionpostgres.Store, scope string) CodecDeps {
	return CodecDeps{
		DB:       db,
		env:      env,
		keyStore: keyStore,
		scope:    scope,
		keys:     make(map[string]*encryption.EncryptedKey),
		sessions: make(map[sessionKey]*envelope.Session),
	}
}

func (d *CodecDeps) close() {
	for _, session := range d.sessions {
		session.Close()
	}
}

func (d *CodecDeps) activeKey(ctx context.Context, subject string) (*encryption.EncryptedKey, error) {
	if key, ok := d.keys[subject]; ok {
		return key, nil
	}
	key, err := d.keyStore.GetActiveKey(ctx, d.DB, d.scope, subject)
	if err != nil {
		return nil, err
	}
	d.keys[subject] = key
	return key, nil
}

func (d *CodecDeps) session(ctx context.Context, subject string) (*envelope.Session, error) {
	key, err := d.activeKey(ctx, subject)
	if err != nil {
		return nil, err
	}
	sk := sessionKey{subject: subject, version: key.KeyVersion}
	if session, ok := d.sessions[sk]; ok {
		return session, nil
	}
	session, err := d.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	d.sessions[sk] = session
	return session, nil
}

func (d *CodecDeps) encryptString(ctx context.Context, subject, field, value string) (string, error) {
	session, err := d.session(ctx, subject)
	if err != nil {
		return "", err
	}
	return session.EncryptString(value, fieldAAD(field))
}

func (d *CodecDeps) decryptString(ctx context.Context, subject, field, ciphertext string) (string, error) {
	session, err := d.session(ctx, subject)
	if err != nil {
		return "", err
	}
	return session.DecryptString(ciphertext, fieldAAD(field))
}

func fieldAAD(field string) []byte {
	return []byte("clinic-field-v1|" + field)
}

func newPatientProfileFieldCodec(field string) FieldCodec[CodecDeps, eventsv1.ConsultationPatientRegistered, string] {
	return FieldCodec[CodecDeps, eventsv1.ConsultationPatientRegistered, string]{
		Encode: func(ctx context.Context, dep CodecDeps, _, streamID string, _ eventsv1.ConsultationPatientRegistered, val string) (json.RawMessage, error) {
			ciphertext, err := dep.encryptString(ctx, streamID, "ConsultationPatientRegistered."+field, val)
			if err != nil {
				return nil, err
			}
			return json.Marshal(ciphertext)
		},
		Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
			var ciphertext string
			if len(raw) == 0 || string(raw) == "null" {
				return "", nil
			}
			if err := json.Unmarshal(raw, &ciphertext); err != nil {
				return "", err
			}
			if ciphertext == "" {
				return "", nil
			}
			plaintext, err := dep.decryptString(ctx, pe.StreamID, "ConsultationPatientRegistered."+field, ciphertext)
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return "", nil
			}
			return plaintext, err
		},
	}
}

func consultationRecordedSubject(pe store.PersistedEvent) (string, error) {
	var wire struct {
		PatientID string `json:"patient_id"`
	}
	if err := json.Unmarshal(pe.Payload, &wire); err != nil {
		return "", err
	}
	return wire.PatientID, nil
}

func newConsultationRecordedFieldCodec(field string) FieldCodec[CodecDeps, eventsv1.ConsultationRecorded, string] {
	return FieldCodec[CodecDeps, eventsv1.ConsultationRecorded, string]{
		Encode: func(ctx context.Context, dep CodecDeps, _, _ string, ev eventsv1.ConsultationRecorded, val string) (json.RawMessage, error) {
			ciphertext, err := dep.encryptString(ctx, ev.PatientID, "ConsultationRecorded."+field, val)
			if err != nil {
				return nil, err
			}
			return json.Marshal(ciphertext)
		},
		Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
			var ciphertext string
			if len(raw) == 0 || string(raw) == "null" {
				return "", nil
			}
			if err := json.Unmarshal(raw, &ciphertext); err != nil {
				return "", err
			}
			if ciphertext == "" {
				return "", nil
			}
			subject, err := consultationRecordedSubject(pe)
			if err != nil {
				return "", err
			}
			plaintext, err := dep.decryptString(ctx, subject, "ConsultationRecorded."+field, ciphertext)
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return "", nil
			}
			return plaintext, err
		},
	}
}

func NewEventCodec(env *envelope.Envelope, keyStore *encryptionpostgres.Store) (*EventCodec, error) {
	custom := CustomCodecs[CodecDeps]{
		ConsultationPatientRegisteredV1FullName:    newPatientProfileFieldCodec("FullName"),
		ConsultationPatientRegisteredV1DateOfBirth: newPatientProfileFieldCodec("DateOfBirth"),
		ConsultationPatientRegisteredV1Email:       newPatientProfileFieldCodec("Email"),
		ConsultationPatientRegisteredV1Phone:       newPatientProfileFieldCodec("Phone"),
		ConsultationRecordedV1Notes:                newConsultationRecordedFieldCodec("Notes"),
		ConsultationRecordedV1Diagnosis:            newConsultationRecordedFieldCodec("Diagnosis"),
	}
	generated, err := NewCodec[CodecDeps](custom)
	if err != nil {
		return nil, err
	}
	return &EventCodec{
		generated: generated,
		env:       env,
		keyStore:  keyStore,
		scope:     PatientKeyScope,
	}, nil
}

type EventCodec struct {
	generated *Codec[CodecDeps]
	env       *envelope.Envelope
	keyStore  *encryptionpostgres.Store
	scope     string
}

func (c *EventCodec) withDeps(db postgres.DBTX) CodecDeps {
	return newCodecDeps(db, c.env, c.keyStore, c.scope)
}

func (c *EventCodec) Encode(ctx context.Context, db postgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	deps := c.withDeps(db)
	defer deps.close()
	out := make([]store.Event, 0, len(events))
	for _, event := range events {
		encoded, err := c.generated.Encode(ctx, deps, streamType, streamID, event)
		if err != nil {
			return nil, err
		}
		out = append(out, encoded)
	}
	return out, nil
}

func (c *EventCodec) Decode(ctx context.Context, db postgres.DBTX, persisted []store.PersistedEvent) ([]any, error) {
	deps := c.withDeps(db)
	defer deps.close()
	out := make([]any, 0, len(persisted))
	for _, pe := range persisted {
		event, err := c.generated.Decode(ctx, deps, pe)
		if err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, nil
}

func (c *EventCodec) DecodeOne(ctx context.Context, db postgres.DBTX, pe store.PersistedEvent) (any, error) {
	deps := c.withDeps(db)
	defer deps.close()
	return c.generated.Decode(ctx, deps, pe)
}
