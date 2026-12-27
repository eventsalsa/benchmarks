// Package crypto provides stack-scoped DEK session memoization for batch reads and writes.
package crypto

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

// SessionCache memoizes unwrapped envelope DEK sessions within a single unit of work.
// Call defer Close() to scrub plaintext DEK material from memory.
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

// Open returns a memoized session for key or unwraps a new one.
func (c *SessionCache) Open(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	ref := keyRef{
		scope:   key.Scope,
		scopeID: key.ScopeID,
		version: key.KeyVersion,
	}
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

// Close scrubs and releases all opened DEK sessions.
func (c *SessionCache) Close() {
	for ref, s := range c.sessions {
		s.Close()
		delete(c.sessions, ref)
	}
}
