package crypto

import (
	"context"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
)

// ScopePatientData is the erasable DEK scope for patient profile and clinical notes in consultations.
const ScopePatientData = "patient_data"

type keyRef struct {
	scope   string
	scopeID string
	version int
}

// SessionCache memoizes opened envelope sessions for a single batch or query.
// Always call defer cache.Close() so plaintext DEKs are zeroed on return.
type SessionCache struct {
	env      *envelope.Envelope
	sessions map[keyRef]*envelope.Session
}

// NewSessionCache creates a stack-scoped SessionCache backed by env.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		env:      env,
		sessions: make(map[keyRef]*envelope.Session),
	}
}

// Open returns a cached envelope.Session for key or opens a new one.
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

// Close closes and zeroes all cached DEK sessions.
func (c *SessionCache) Close() {
	for ref, s := range c.sessions {
		s.Close()
		delete(c.sessions, ref)
	}
}
