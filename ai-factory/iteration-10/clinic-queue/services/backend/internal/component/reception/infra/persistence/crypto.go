package persistence

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX abstracts pgx.Tx and *pgxpool.Pool for explicit transaction passing.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CryptoDeps bundles encryption services for reception persistence and projections.
type CryptoDeps struct {
	Env      *envelope.Envelope
	KeyStore *encpostgres.Store
	Hasher   *hash.HMACHasher
}

// SessionCache holds stack-scoped envelope sessions opened during one batch codec call.
type SessionCache struct {
	env      *envelope.Envelope
	keyStore *encpostgres.Store
	db       DBTX
	sessions map[sessionKey]*envelope.Session
}

type sessionKey struct {
	scope   string
	scopeID string
	version int
}

// NewSessionCache creates a stack-scoped session cache bound to an explicit DBTX.
func (c *CryptoDeps) NewSessionCache(db DBTX) *SessionCache {
	return &SessionCache{
		env:      c.Env,
		keyStore: c.KeyStore,
		db:       db,
		sessions: make(map[sessionKey]*envelope.Session),
	}
}

// Close scrubs and closes all opened envelope sessions.
func (sc *SessionCache) Close() {
	for k, s := range sc.sessions {
		s.Close()
		delete(sc.sessions, k)
	}
}

type encryptedString struct {
	ScopeID    string `json:"sid"`
	KeyVersion int    `json:"kv"`
	Ciphertext string `json:"ct"`
}

func (sc *SessionCache) activeSession(ctx context.Context, scope, scopeID string) (*envelope.Session, int, error) {
	key, err := sc.keyStore.GetActiveKey(ctx, sc.db, scope, scopeID)
	if err != nil {
		return nil, 0, err
	}
	sk := sessionKey{scope: scope, scopeID: scopeID, version: key.KeyVersion}
	if s, ok := sc.sessions[sk]; ok {
		return s, key.KeyVersion, nil
	}
	s, err := sc.env.OpenSession(ctx, key)
	if err != nil {
		return nil, 0, err
	}
	sc.sessions[sk] = s
	return s, key.KeyVersion, nil
}

func (sc *SessionCache) sessionByVersion(ctx context.Context, scope, scopeID string, version int) (*envelope.Session, error) {
	sk := sessionKey{scope: scope, scopeID: scopeID, version: version}
	if s, ok := sc.sessions[sk]; ok {
		return s, nil
	}
	key, err := sc.keyStore.GetKey(ctx, sc.db, scope, scopeID, version)
	if err != nil {
		return nil, err
	}
	s, err := sc.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	sc.sessions[sk] = s
	return s, nil
}

// EncryptBytes encrypts plaintext using the active key for scope/scopeID.
func (sc *SessionCache) EncryptBytes(ctx context.Context, scope, scopeID, aad string, plaintext []byte) ([]byte, int, error) {
	s, kv, err := sc.activeSession(ctx, scope, scopeID)
	if err != nil {
		return nil, 0, err
	}
	ct, err := s.Encrypt(plaintext, []byte(aad))
	if err != nil {
		return nil, 0, err
	}
	return ct, kv, nil
}

// DecryptErasableBytes decrypts erasable ciphertext, returning nil on ErrKeyNotFound.
func (sc *SessionCache) DecryptErasableBytes(ctx context.Context, scope, scopeID, aad string, ct []byte) ([]byte, error) {
	if len(ct) == 0 {
		return nil, nil
	}
	s, _, err := sc.activeSession(ctx, scope, scopeID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return nil, nil
		}
		return nil, err
	}
	pt, err := s.Decrypt(ct, []byte(aad))
	if err != nil {
		return nil, err
	}
	return pt, nil
}

// DecryptRotatableBytes decrypts version-pinned rotatable ciphertext; fails fast on missing key.
func (sc *SessionCache) DecryptRotatableBytes(ctx context.Context, scope, scopeID, aad string, version int, ct []byte) ([]byte, error) {
	if len(ct) == 0 {
		return nil, nil
	}
	s, err := sc.sessionByVersion(ctx, scope, scopeID, version)
	if err != nil {
		return nil, err
	}
	return s.Decrypt(ct, []byte(aad))
}

func (sc *SessionCache) encodeField(ctx context.Context, scope, scopeID, fieldAAD, plaintext string) (json.RawMessage, error) {
	ct, kv, err := sc.EncryptBytes(ctx, scope, scopeID, fieldAAD, []byte(plaintext))
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(encryptedString{
		ScopeID:    scopeID,
		KeyVersion: kv,
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	})
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (sc *SessionCache) decodeField(ctx context.Context, scope, fieldAAD string, raw json.RawMessage, erasable bool) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var env encryptedString
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("reception: decode encrypted field envelope: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return "", fmt.Errorf("reception: decode encrypted field base64: %w", err)
	}
	if erasable {
		pt, err := sc.DecryptErasableBytes(ctx, scope, env.ScopeID, fieldAAD, ct)
		if err != nil {
			return "", err
		}
		return string(pt), nil
	}
	pt, err := sc.DecryptRotatableBytes(ctx, scope, env.ScopeID, fieldAAD, env.KeyVersion, ct)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}
