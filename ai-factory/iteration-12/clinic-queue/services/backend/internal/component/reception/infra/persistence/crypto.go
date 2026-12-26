package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX matches *pgxpool.Pool and pgx.Tx for explicit transaction passing.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SessionCache memoizes unwrapped *envelope.Session instances for a single batch operation.
// Always defer Close() so plaintext DEKs are scrubbed from memory via encryption.ZeroBytes.
type SessionCache struct {
	keyStore *encryptionpg.Store
	env      *envelope.Envelope
	sessions map[string]*envelope.Session
}

// NewSessionCache creates a stack-scoped SessionCache.
func NewSessionCache(keyStore *encryptionpg.Store, env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		keyStore: keyStore,
		env:      env,
		sessions: make(map[string]*envelope.Session),
	}
}

// Close scrubs and releases all opened envelope sessions.
func (c *SessionCache) Close() {
	for k, s := range c.sessions {
		s.Close()
		delete(c.sessions, k)
	}
}

// SessionFor fetches the active DEK for (scope, scopeID) using db and caches the session.
// NEVER calls CreateKey — missing keys fail closed so destroyed DEKs cannot be resurrected.
func (c *SessionCache) SessionFor(ctx context.Context, db DBTX, scope, scopeID string) (*envelope.Session, error) {
	cacheKey := scope + ":" + scopeID
	if s, ok := c.sessions[cacheKey]; ok {
		return s, nil
	}
	key, err := c.keyStore.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		return nil, err
	}
	sess, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[cacheKey] = sess
	return sess, nil
}

// FieldDep carries explicit DBTX and stack-scoped SessionCache into eventmap-gen custom codecs.
type FieldDep struct {
	DB       DBTX
	Sessions *SessionCache
}

// EncryptRawString encrypts plaintext with the subject's active DEK and returns raw ciphertext bytes.
func EncryptRawString(ctx context.Context, dep FieldDep, scopeID, plaintext string, aad []byte) ([]byte, error) {
	sess, err := dep.Sessions.SessionFor(ctx, dep.DB, PatientPIIScope, scopeID)
	if err != nil {
		return nil, fmt.Errorf("load active dek for %s: %w", scopeID, err)
	}
	ct, err := sess.Encrypt([]byte(plaintext), aad)
	if err != nil {
		return nil, fmt.Errorf("encrypt field: %w", err)
	}
	return ct, nil
}

// DecryptRawString decrypts ciphertext with the subject's DEK.
// Returns ("", nil) when the DEK has been destroyed/not found (crypto-shredded erasure).
func DecryptRawString(ctx context.Context, dep FieldDep, scopeID string, ct, aad []byte) (string, error) {
	if len(ct) == 0 {
		return "", nil
	}
	sess, err := dep.Sessions.SessionFor(ctx, dep.DB, PatientPIIScope, scopeID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return "", nil
		}
		return "", fmt.Errorf("load dek for %s: %w", scopeID, err)
	}
	pt, err := sess.Decrypt(ct, aad)
	if err != nil {
		return "", fmt.Errorf("decrypt field: %w", err)
	}
	return string(pt), nil
}

// EncodeEncryptedString encodes a string field into a JSON-wrapped ciphertext RawMessage.
func EncodeEncryptedString(ctx context.Context, dep FieldDep, scopeID, val string, aad []byte) (json.RawMessage, error) {
	ct, err := EncryptRawString(ctx, dep, scopeID, val, aad)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(ct)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// DecodeEncryptedString decodes a JSON-wrapped ciphertext RawMessage back into plaintext ("" if erased).
func DecodeEncryptedString(ctx context.Context, dep FieldDep, scopeID string, raw json.RawMessage, aad []byte) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var ct []byte
	if err := json.Unmarshal(raw, &ct); err != nil {
		return "", fmt.Errorf("unmarshal ciphertext: %w", err)
	}
	return DecryptRawString(ctx, dep, scopeID, ct, aad)
}

// EncodeEncryptedStringPtr encodes an optional *string field (SQL JSON null when nil or empty).
func EncodeEncryptedStringPtr(ctx context.Context, dep FieldDep, scopeID string, val *string, aad []byte) (json.RawMessage, error) {
	if val == nil || *val == "" {
		return json.RawMessage("null"), nil
	}
	return EncodeEncryptedString(ctx, dep, scopeID, *val, aad)
}

// DecodeEncryptedStringPtr decodes an optional *string field (nil if null or erased).
func DecodeEncryptedStringPtr(ctx context.Context, dep FieldDep, scopeID string, raw json.RawMessage, aad []byte) (*string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	pt, err := DecodeEncryptedString(ctx, dep, scopeID, raw, aad)
	if err != nil {
		return nil, err
	}
	if pt == "" {
		return nil, nil
	}
	return &pt, nil
}

// EmailBlindIndex computes a canonicalized HMAC blind index for non-empty emails.
// Returns nil (SQL NULL) when email is nil, empty, or whitespace-only.
func EmailBlindIndex(hasher *hash.HMACHasher, email *string) *string {
	if email == nil {
		return nil
	}
	canon := strings.ToLower(strings.TrimSpace(*email))
	if canon == "" {
		return nil
	}
	digest := hasher.Hash(canon)
	return &digest
}
