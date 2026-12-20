package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
)

const ContactPhoneScope = "triage.patient_contact"

// DBTX is the explicit pgx executor contract shared by pgx.Tx and *pgxpool.Pool.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CodecDeps carries the explicit transaction executor and encryption dependencies
// needed by custom field codecs during a batch Encode or Decode call.
type CodecDeps struct {
	DBTX     DBTX
	KeyStore *encpostgres.Store
	Envelope *envelope.Envelope
	Scope    string
	Sessions *SessionCache
}

type sessionKey struct {
	scope      string
	scopeID    string
	keyVersion int
}

// SessionCache memoizes opened envelope sessions across one EventCodec batch call
// so plaintext DEKs are unwrapped at most once per key version and scrubbed on Close.
type SessionCache struct {
	sessions map[sessionKey]*envelope.Session
}

func newSessionCache() *SessionCache {
	return &SessionCache{sessions: make(map[sessionKey]*envelope.Session)}
}

func (c *SessionCache) open(ctx context.Context, env *envelope.Envelope, key *encryption.EncryptedKey) (*envelope.Session, error) {
	k := sessionKey{scope: key.Scope, scopeID: key.ScopeID, keyVersion: key.KeyVersion}
	if session, ok := c.sessions[k]; ok {
		return session, nil
	}
	session, err := env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[k] = session
	return session, nil
}

// Close scrubs every plaintext DEK held by cached sessions.
func (c *SessionCache) Close() {
	for key, session := range c.sessions {
		session.Close()
		delete(c.sessions, key)
	}
}

type encryptedField struct {
	KeyVersion int    `json:"key_version"`
	Ciphertext []byte `json:"ciphertext"`
}

// EventCodec adapts the generated eventmap codec to cqrspostgres.EventCodec[any]
// while supplying stack-scoped encryption dependencies per batch call.
type EventCodec struct {
	codec    *Codec[CodecDeps]
	keyStore *encpostgres.Store
	env      *envelope.Envelope
	scope    string
}

func NewEventCodec(keyStore *encpostgres.Store, env *envelope.Envelope) (*EventCodec, error) {
	codec, err := NewCodec(CustomCodecs[CodecDeps]{
		PatientCheckedInV1ContactPhone: FieldCodec[CodecDeps, eventsv1.PatientCheckedIn, string]{
			Encode: encodeContactPhone,
			Decode: decodeContactPhone,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("triage event codec: %w", err)
	}
	return &EventCodec{
		codec:    codec,
		keyStore: keyStore,
		env:      env,
		scope:    ContactPhoneScope,
	}, nil
}

func (e *EventCodec) Encode(
	ctx context.Context,
	db cqrspostgres.DBTX,
	streamType, streamID string,
	events []any,
) ([]store.Event, error) {
	sessions := newSessionCache()
	defer sessions.Close()

	deps := CodecDeps{
		DBTX:     db,
		KeyStore: e.keyStore,
		Envelope: e.env,
		Scope:    e.scope,
		Sessions: sessions,
	}

	encoded := make([]store.Event, len(events))
	for i := range events {
		se, err := e.codec.Encode(ctx, deps, streamType, streamID, events[i])
		if err != nil {
			return nil, err
		}
		encoded[i] = se
	}
	return encoded, nil
}

func (e *EventCodec) Decode(
	ctx context.Context,
	db cqrspostgres.DBTX,
	events []store.PersistedEvent,
) ([]any, error) {
	sessions := newSessionCache()
	defer sessions.Close()

	deps := CodecDeps{
		DBTX:     db,
		KeyStore: e.keyStore,
		Envelope: e.env,
		Scope:    e.scope,
		Sessions: sessions,
	}

	decoded := make([]any, len(events))
	for i := range events {
		ev, err := e.codec.Decode(ctx, deps, events[i])
		if err != nil {
			return nil, err
		}
		decoded[i] = ev
	}
	return decoded, nil
}

func encodeContactPhone(
	ctx context.Context,
	dep CodecDeps,
	_, _ string,
	ev eventsv1.PatientCheckedIn,
	val string,
) (json.RawMessage, error) {
	key, err := dep.KeyStore.GetActiveKey(ctx, dep.DBTX, dep.Scope, ev.PatientID)
	if err != nil {
		return nil, fmt.Errorf("load active patient contact key: %w", err)
	}

	session, err := dep.Sessions.open(ctx, dep.Envelope, key)
	if err != nil {
		return nil, fmt.Errorf("open patient contact session: %w", err)
	}

	ciphertext, err := session.Encrypt([]byte(val), nil)
	if err != nil {
		return nil, fmt.Errorf("encrypt contact phone: %w", err)
	}

	raw, err := json.Marshal(encryptedField{
		KeyVersion: key.KeyVersion,
		Ciphertext: ciphertext,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal encrypted contact phone: %w", err)
	}
	return raw, nil
}

func decodeContactPhone(
	ctx context.Context,
	dep CodecDeps,
	pe store.PersistedEvent,
	raw json.RawMessage,
) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}

	var field encryptedField
	if err := json.Unmarshal(raw, &field); err != nil {
		return "", fmt.Errorf("decode encrypted contact phone field: %w", err)
	}
	if field.KeyVersion <= 0 {
		return "", fmt.Errorf("decode encrypted contact phone field: invalid key version %d", field.KeyVersion)
	}

	var ids struct {
		PatientID string `json:"patient_id"`
	}
	if err := json.Unmarshal(pe.Payload, &ids); err != nil {
		return "", fmt.Errorf("read patient_id for contact phone: %w", err)
	}

	key, err := dep.KeyStore.GetKey(ctx, dep.DBTX, dep.Scope, ids.PatientID, field.KeyVersion)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load patient contact key: %w", err)
	}

	session, err := dep.Sessions.open(ctx, dep.Envelope, key)
	if err != nil {
		return "", fmt.Errorf("open patient contact session: %w", err)
	}

	plaintext, err := session.Decrypt(field.Ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt contact phone: %w", err)
	}
	return string(plaintext), nil
}
