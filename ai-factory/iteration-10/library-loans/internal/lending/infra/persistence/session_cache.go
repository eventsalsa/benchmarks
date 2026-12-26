package persistence

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpg "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
)

const PatronContactScope = "patron_contact"

type sessionKey struct {
	scope      string
	scopeID    string
	keyVersion int
}

// SessionCache caches unwrapped envelope.Sessions for the lifetime of a single
// command or query call. Always call defer cache.Close() so plaintext DEKs are
// scrubbed via encryption.ZeroBytes.
type SessionCache struct {
	keyStore *encpg.Store
	env      *envelope.Envelope
	sessions map[sessionKey]*envelope.Session
}

func NewSessionCache(keyStore *encpg.Store, env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		keyStore: keyStore,
		env:      env,
		sessions: make(map[sessionKey]*envelope.Session),
	}
}

func (c *SessionCache) ActiveSession(ctx context.Context, conn pgx.Tx, scope, scopeID string) (*envelope.Session, int, error) {
	key, err := c.keyStore.GetActiveKey(ctx, conn, scope, scopeID)
	if err != nil {
		return nil, 0, err
	}
	k := sessionKey{scope: scope, scopeID: scopeID, keyVersion: key.KeyVersion}
	if s, ok := c.sessions[k]; ok {
		return s, key.KeyVersion, nil
	}
	s, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, 0, fmt.Errorf("open encryption session: %w", err)
	}
	c.sessions[k] = s
	return s, key.KeyVersion, nil
}

func (c *SessionCache) SessionByVersion(ctx context.Context, conn pgx.Tx, scope, scopeID string, version int) (*envelope.Session, error) {
	k := sessionKey{scope: scope, scopeID: scopeID, keyVersion: version}
	if s, ok := c.sessions[k]; ok {
		return s, nil
	}
	key, err := c.keyStore.GetKey(ctx, conn, scope, scopeID, version)
	if err != nil {
		return nil, err
	}
	s, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("open encryption session: %w", err)
	}
	c.sessions[k] = s
	return s, nil
}

func (c *SessionCache) Close() {
	for _, s := range c.sessions {
		s.Close()
	}
	clear(c.sessions)
}

func patronFieldAAD(patronID, field string) []byte {
	return []byte("lending:patron:" + patronID + ":" + field)
}

func isKeyNotFound(err error) bool {
	return errors.Is(err, encryption.ErrKeyNotFound)
}

func isKeyDestroyed(err error) bool {
	return errors.Is(err, encryption.ErrKeyDestroyed)
}
