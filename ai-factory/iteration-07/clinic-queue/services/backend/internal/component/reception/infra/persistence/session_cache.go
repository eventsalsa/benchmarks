package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
)

// DBTX is the explicit database executor used for key lookups within a transaction or pool.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, rows ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type sessionKey struct {
	scope      string
	scopeID    string
	keyVersion int
}

type sessionCache struct {
	env      *envelope.Envelope
	sessions map[sessionKey]*envelope.Session
}

func newSessionCache(env *envelope.Envelope) *sessionCache {
	return &sessionCache{env: env, sessions: make(map[sessionKey]*envelope.Session)}
}

func (c *sessionCache) open(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	k := sessionKey{scope: key.Scope, scopeID: key.ScopeID, keyVersion: key.KeyVersion}
	if existing, ok := c.sessions[k]; ok {
		return existing, nil
	}
	session, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[k] = session
	return session, nil
}

func (c *sessionCache) Close() {
	for _, session := range c.sessions {
		session.Close()
	}
	c.sessions = nil
}

type fieldDeps struct {
	db       DBTX
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
	sessions *sessionCache
}

func newFieldDeps(db DBTX, keyStore *encryptionpostgres.Store, env *envelope.Envelope) *fieldDeps {
	return &fieldDeps{db: db, keyStore: keyStore, env: env, sessions: newSessionCache(env)}
}

func (d *fieldDeps) Close() {
	if d.sessions != nil {
		d.sessions.Close()
	}
}

type ciphertextEnvelope struct {
	CT         string `json:"ct"`
	Scope      string `json:"scope"`
	ScopeID    string `json:"sid"`
	KeyVersion int    `json:"kv"`
}

func fieldAAD(eventType, field string) []byte {
	return []byte("reception:" + eventType + ":" + field)
}

func snapshotFieldAAD(streamType, field string) []byte {
	return []byte("reception.snapshot:" + streamType + ":" + field)
}

func (d *fieldDeps) activeKey(ctx context.Context, scope, scopeID string) (*encryption.EncryptedKey, error) {
	key, err := d.keyStore.GetActiveKey(ctx, d.db, scope, scopeID)
	if err == nil {
		return key, nil
	}
	if errors.Is(err, encryption.ErrKeyNotFound) {
		destroyed, destroyedErr := d.keyStore.IsDestroyed(ctx, d.db, scope, scopeID)
		if destroyedErr != nil {
			return nil, destroyedErr
		}
		if destroyed {
			return nil, encryption.ErrKeyDestroyed
		}
		return nil, encryption.ErrKeyNotFound
	}
	return nil, err
}

func (d *fieldDeps) encryptErasable(ctx context.Context, scope, scopeID, eventType, field, plaintext string) (json.RawMessage, error) {
	return d.encryptField(ctx, scope, scopeID, fieldAAD(eventType, field), plaintext)
}

func (d *fieldDeps) encryptRotatable(ctx context.Context, scope, scopeID, eventType, field, plaintext string) (json.RawMessage, error) {
	return d.encryptField(ctx, scope, scopeID, fieldAAD(eventType, field), plaintext)
}

func (d *fieldDeps) encryptField(ctx context.Context, scope, scopeID string, aad []byte, plaintext string) (json.RawMessage, error) {
	if plaintext == "" {
		return json.RawMessage(`""`), nil
	}
	key, err := d.activeKey(ctx, scope, scopeID)
	if err != nil {
		return nil, err
	}
	session, err := d.sessions.open(ctx, key)
	if err != nil {
		return nil, err
	}
	ciphertext, err := session.EncryptString(plaintext, aad)
	if err != nil {
		return nil, err
	}
	env := ciphertextEnvelope{
		CT:         ciphertext,
		Scope:      scope,
		ScopeID:    scopeID,
		KeyVersion: key.KeyVersion,
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (d *fieldDeps) decryptErasable(ctx context.Context, scope, scopeID string, aad []byte, raw json.RawMessage) (string, error) {
	return d.decryptField(ctx, scope, scopeID, aad, raw, true)
}

func (d *fieldDeps) decryptRotatable(ctx context.Context, scope, scopeID string, aad []byte, raw json.RawMessage) (string, error) {
	return d.decryptField(ctx, scope, scopeID, aad, raw, false)
}

func (d *fieldDeps) decryptField(
	ctx context.Context,
	scope, scopeID string,
	aad []byte,
	raw json.RawMessage,
	erasable bool,
) (string, error) {
	trimmed := trimJSONSpace(raw)
	if len(trimmed) == 0 {
		return "", nil
	}
	if trimmed[0] == '"' {
		var plaintext string
		if err := json.Unmarshal(trimmed, &plaintext); err != nil {
			return "", fmt.Errorf("decode encrypted field: %w", err)
		}
		if plaintext == "" {
			return "", nil
		}
		return "", fmt.Errorf("decode encrypted field: non-empty plaintext is not valid ciphertext")
	}
	if trimmed[0] != '{' {
		return "", fmt.Errorf("decode encrypted field: expected ciphertext envelope")
	}
	var env ciphertextEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return "", fmt.Errorf("decode encrypted field: %w", err)
	}
	if env.CT == "" || env.KeyVersion <= 0 {
		return "", fmt.Errorf("decode encrypted field: incomplete ciphertext envelope")
	}
	if env.Scope != "" && env.Scope != scope {
		return "", fmt.Errorf("decode encrypted field: unexpected scope %q", env.Scope)
	}
	if env.ScopeID != "" && env.ScopeID != scopeID {
		return "", fmt.Errorf("decode encrypted field: unexpected scope id")
	}
	key, err := d.keyStore.GetKey(ctx, d.db, scope, scopeID, env.KeyVersion)
	if err != nil {
		if erasable && (errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed)) {
			return "", nil
		}
		return "", err
	}
	session, err := d.sessions.open(ctx, key)
	if err != nil {
		return "", err
	}
	return session.DecryptString(env.CT, aad)
}

func trimJSONSpace(raw []byte) []byte {
	start := 0
	for start < len(raw) {
		switch raw[start] {
		case ' ', '\n', '\r', '\t':
			start++
		default:
			goto trimEnd
		}
	}
trimEnd:
	end := len(raw)
	for end > start {
		switch raw[end-1] {
		case ' ', '\n', '\r', '\t':
			end--
		default:
			return raw[start:end]
		}
	}
	return raw[start:end]
}

func subjectFromPayload(payload []byte, field string) string {
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(payload, &wire); err != nil {
		return ""
	}
	raw, ok := wire[field]
	if !ok {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}
