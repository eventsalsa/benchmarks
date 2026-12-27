package persistence

import (
	"context"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
)

type keyRef struct {
	scope   string
	scopeID string
	version int
}

// SessionCache memoizes opened envelope DEK sessions within a single batch or transaction
// and zeroes plaintext DEK material when Close is called.
type SessionCache struct {
	env      *envelope.Envelope
	sessions map[keyRef]*envelope.Session
}

// NewSessionCache creates an empty stack-scoped SessionCache.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		env:      env,
		sessions: make(map[keyRef]*envelope.Session),
	}
}

// Open returns a cached session for key or opens and caches a new one.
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

// Close closes every cached session and scrubs plaintext DEK bytes.
func (c *SessionCache) Close() {
	for ref, s := range c.sessions {
		s.Close()
		delete(c.sessions, ref)
	}
}
