package persistence

import (
	"context"
	"sync"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
)

type sessionKey struct {
	scope      string
	scopeID    string
	keyVersion int
}

// SessionCache is a stack-scoped cache of opened envelope sessions. Call Close
// via defer so every plaintext DEK is scrubbed from memory when the unit of work ends.
type SessionCache struct {
	mu       sync.Mutex
	sessions map[sessionKey]*envelope.Session
}

// NewSessionCache creates an empty stack-scoped session cache.
func NewSessionCache() *SessionCache {
	return &SessionCache{sessions: make(map[sessionKey]*envelope.Session)}
}

// Open returns the cached session for key's scope or opens and caches a new one.
func (c *SessionCache) Open(
	ctx context.Context,
	env *envelope.Envelope,
	key *encryption.EncryptedKey,
) (*envelope.Session, error) {
	k := key.KeyScope()
	sk := sessionKey{scope: k.Scope, scopeID: k.ScopeID, keyVersion: k.KeyVersion}

	c.mu.Lock()
	defer c.mu.Unlock()
	if session, ok := c.sessions[sk]; ok {
		return session, nil
	}
	session, err := env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[sk] = session
	return session, nil
}

// Close scrubs and closes every session opened through this cache.
func (c *SessionCache) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, session := range c.sessions {
		session.Close()
	}
	c.sessions = make(map[sessionKey]*envelope.Session)
}
