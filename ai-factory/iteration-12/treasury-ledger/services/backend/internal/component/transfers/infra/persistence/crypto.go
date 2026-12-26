package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
)

const (
	// KeyScopeAccountDetails is the rotatable DEK scope for transfer banking details.
	KeyScopeAccountDetails = "transfers_account_details"
)

type encryptedField struct {
	KeyVersion int    `json:"kv"`
	Ciphertext []byte `json:"ct"`
}

type sessionKey struct {
	scope      string
	scopeID    string
	keyVersion int
}

// SessionCache holds stack-scoped unwrapped DEK sessions for a single batch
// EventCodec call. Always defer Close() to scrub plaintext DEKs from memory.
type SessionCache struct {
	env      *envelope.Envelope
	keyStore *encpostgres.Store
	sessions map[sessionKey]*envelope.Session
}

// NewSessionCache creates an empty stack-scoped SessionCache.
func NewSessionCache(env *envelope.Envelope, keyStore *encpostgres.Store) *SessionCache {
	return &SessionCache{
		env:      env,
		keyStore: keyStore,
		sessions: make(map[sessionKey]*envelope.Session),
	}
}

// Close scrubs and releases all opened DEK sessions.
func (c *SessionCache) Close() {
	for k, s := range c.sessions {
		s.Close()
		delete(c.sessions, k)
	}
}

func (c *SessionCache) getOrOpenActive(ctx context.Context, db cqrspostgres.DBTX, scope, scopeID string) (int, *envelope.Session, error) {
	key, err := c.keyStore.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			// Provision v1 DEK on first write for this rotatable scope.
			key, err = c.keyStore.CreateKey(ctx, db, scope, scopeID)
			if err != nil {
				return 0, nil, fmt.Errorf("create active key (%s/%s): %w", scope, scopeID, err)
			}
		} else {
			return 0, nil, fmt.Errorf("get active key (%s/%s): %w", scope, scopeID, err)
		}
	}
	s, err := c.openCached(ctx, key)
	if err != nil {
		return 0, nil, err
	}
	return key.KeyVersion, s, nil
}

func (c *SessionCache) getOrOpenVersion(ctx context.Context, db cqrspostgres.DBTX, scope, scopeID string, version int) (*envelope.Session, error) {
	sk := sessionKey{scope: scope, scopeID: scopeID, keyVersion: version}
	if s, ok := c.sessions[sk]; ok {
		return s, nil
	}
	key, err := c.keyStore.GetKey(ctx, db, scope, scopeID, version)
	if err != nil {
		return nil, fmt.Errorf("get key (%s/%s v%d): %w", scope, scopeID, version, err)
	}
	return c.openCached(ctx, key)
}

func (c *SessionCache) openCached(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	sk := sessionKey{scope: key.Scope, scopeID: key.ScopeID, keyVersion: key.KeyVersion}
	if s, ok := c.sessions[sk]; ok {
		return s, nil
	}
	s, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("open session (%s/%s v%d): %w", key.Scope, key.ScopeID, key.KeyVersion, err)
	}
	c.sessions[sk] = s
	return s, nil
}

// FieldDeps carries explicit transaction/connection and stack-scoped SessionCache
// into eventmap-gen custom field codecs.
type FieldDeps struct {
	DB       cqrspostgres.DBTX
	Sessions *SessionCache
}

func fieldAAD(scope, scopeID, field string) []byte {
	return []byte(scope + ":" + scopeID + ":" + field)
}

// EncryptStringField encrypts a rotatable string field and wraps it with key version metadata.
func EncryptStringField(ctx context.Context, dep FieldDeps, scopeID, field, plaintext string) (json.RawMessage, error) {
	kv, sess, err := dep.Sessions.getOrOpenActive(ctx, dep.DB, KeyScopeAccountDetails, scopeID)
	if err != nil {
		return nil, err
	}
	ct, err := sess.Encrypt([]byte(plaintext), fieldAAD(KeyScopeAccountDetails, scopeID, field))
	if err != nil {
		return nil, fmt.Errorf("encrypt %s: %w", field, err)
	}
	return json.Marshal(encryptedField{KeyVersion: kv, Ciphertext: ct})
}

// DecryptStringField decrypts a rotatable string field using its pinned key version.
// Missing keys fail fast (never redacted).
func DecryptStringField(ctx context.Context, dep FieldDeps, scopeID, field string, raw json.RawMessage) (string, error) {
	var ef encryptedField
	if err := json.Unmarshal(raw, &ef); err != nil {
		return "", fmt.Errorf("unmarshal encrypted %s: %w", field, err)
	}
	if ef.KeyVersion <= 0 || len(ef.Ciphertext) == 0 {
		return "", fmt.Errorf("invalid encrypted envelope for %s", field)
	}
	sess, err := dep.Sessions.getOrOpenVersion(ctx, dep.DB, KeyScopeAccountDetails, scopeID, ef.KeyVersion)
	if err != nil {
		return "", err
	}
	pt, err := sess.Decrypt(ef.Ciphertext, fieldAAD(KeyScopeAccountDetails, scopeID, field))
	if err != nil {
		return "", fmt.Errorf("decrypt %s: %w", field, err)
	}
	return string(pt), nil
}

// SnapshotEncryptTransformer returns a snapshot.PayloadTransformer encrypting
// compressed snapshot payloads under the Transfer's rotatable DEK.
func SnapshotEncryptTransformer(env *envelope.Envelope, keyStore *encpostgres.Store) snapshot.PayloadTransformer {
	return snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			sessions := NewSessionCache(env, keyStore)
			defer sessions.Close()
			kv, sess, err := sessions.getOrOpenActive(ctx, tx, KeyScopeAccountDetails, meta.StreamID)
			if err != nil {
				return nil, err
			}
			ct, err := sess.Encrypt(payload, fieldAAD(KeyScopeAccountDetails, meta.StreamID, "snapshot"))
			if err != nil {
				return nil, fmt.Errorf("encrypt transfer snapshot: %w", err)
			}
			return json.Marshal(encryptedField{KeyVersion: kv, Ciphertext: ct})
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			var ef encryptedField
			if err := json.Unmarshal(payload, &ef); err != nil {
				return nil, fmt.Errorf("unmarshal encrypted transfer snapshot: %w", err)
			}
			sessions := NewSessionCache(env, keyStore)
			defer sessions.Close()
			sess, err := sessions.getOrOpenVersion(ctx, tx, KeyScopeAccountDetails, meta.StreamID, ef.KeyVersion)
			if err != nil {
				return nil, err
			}
			pt, err := sess.Decrypt(ef.Ciphertext, fieldAAD(KeyScopeAccountDetails, meta.StreamID, "snapshot"))
			if err != nil {
				return nil, fmt.Errorf("decrypt transfer snapshot: %w", err)
			}
			return pt, nil
		},
	)
}
