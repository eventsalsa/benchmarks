package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
)

const (
	// AccountKeyScope is the rotatable encryption key scope for account banking details.
	AccountKeyScope = "account_banking"
	// JournalEntryKeyScope is the rotatable encryption key scope for journal entry snapshots.
	JournalEntryKeyScope = "journal_entry"
	// AccountStreamType is the canonical event-store stream type for Account aggregates.
	AccountStreamType = "Account"
	// JournalEntryStreamType is the canonical event-store stream type for JournalEntry aggregates.
	JournalEntryStreamType = "JournalEntry"
)

type keyRef struct {
	scope   string
	scopeID string
	version int
}

// SessionCache memoizes opened envelope sessions for the lifetime of a single batch
// and scrubs plaintext DEKs on Close.
type SessionCache struct {
	env      *envelope.Envelope
	sessions map[keyRef]*envelope.Session
}

// NewSessionCache creates a stack-scoped SessionCache.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		env:      env,
		sessions: make(map[keyRef]*envelope.Session),
	}
}

// Open returns a cached session for key or opens a new one.
func (c *SessionCache) Open(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	ref := keyRef{scope: key.Scope, scopeID: key.ScopeID, version: key.KeyVersion}
	if s, ok := c.sessions[ref]; ok {
		return s, nil
	}
	s, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[ref] = s
	return s, nil
}

// Close scrubs all cached plaintext DEKs.
func (c *SessionCache) Close() {
	for ref, s := range c.sessions {
		s.Close()
		delete(c.sessions, ref)
	}
}

// CodecDeps carries the explicit DBTX and session cache for a single batch encode/decode.
type CodecDeps struct {
	DBTX     cqrspostgres.DBTX
	KeyStore *encpostgres.Store
	Sessions *SessionCache
}

type versionedCiphertext struct {
	KeyVersion int    `json:"kv"`
	Ciphertext string `json:"ct"`
}

func encodeRotatable(ctx context.Context, d CodecDeps, scope, scopeID, plaintext string, aad []byte) ([]byte, error) {
	key, err := d.KeyStore.GetActiveKey(ctx, d.DBTX, scope, scopeID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		key, err = d.KeyStore.CreateKey(ctx, d.DBTX, scope, scopeID)
		if errors.Is(err, encryption.ErrKeyExists) {
			key, err = d.KeyStore.GetActiveKey(ctx, d.DBTX, scope, scopeID)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("load active key %s/%s: %w", scope, scopeID, err)
	}
	sess, err := d.Sessions.Open(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("open session %s/%s: %w", scope, scopeID, err)
	}
	ct, err := sess.EncryptString(plaintext, aad)
	if err != nil {
		return nil, fmt.Errorf("encrypt field %s/%s: %w", scope, scopeID, err)
	}
	return json.Marshal(versionedCiphertext{
		KeyVersion: key.KeyVersion,
		Ciphertext: ct,
	})
}

func decodeRotatable(ctx context.Context, d CodecDeps, scope, scopeID string, raw, aad []byte) (string, error) {
	var vc versionedCiphertext
	if err := json.Unmarshal(raw, &vc); err != nil {
		return "", fmt.Errorf("unmarshal versioned ciphertext: %w", err)
	}
	if vc.KeyVersion <= 0 || vc.Ciphertext == "" {
		return "", fmt.Errorf("invalid versioned ciphertext for %s/%s", scope, scopeID)
	}
	key, err := d.KeyStore.GetKey(ctx, d.DBTX, scope, scopeID, vc.KeyVersion)
	if err != nil {
		return "", fmt.Errorf("load key %s/%s v%d: %w", scope, scopeID, vc.KeyVersion, err)
	}
	sess, err := d.Sessions.Open(ctx, key)
	if err != nil {
		return "", fmt.Errorf("open session %s/%s v%d: %w", scope, scopeID, vc.KeyVersion, err)
	}
	return sess.DecryptString(vc.Ciphertext, aad)
}
