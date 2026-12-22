package persistence

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
)

// PatientKeyScope is the consultation bounded context's patient-scoped erasable DEK scope.
const PatientKeyScope = "consultation_patient"

// Keys bundles the PostgreSQL key store and envelope engine used by consultation codecs.
type Keys struct {
	Store    *encpostgres.Store
	Envelope *envelope.Envelope
}

type sessionKey struct {
	scope   string
	scopeID string
	version int
}

// SessionCache memoizes unwrapped envelope sessions for one codec or query call.
type SessionCache struct {
	env      *envelope.Envelope
	sessions map[sessionKey]*envelope.Session
}

// NewSessionCache creates a stack-scoped session cache that must be closed by the caller.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{env: env, sessions: make(map[sessionKey]*envelope.Session)}
}

// Get returns a cached session for key, opening it on first use.
func (c *SessionCache) Get(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	sk := sessionKey{scope: key.Scope, scopeID: key.ScopeID, version: key.KeyVersion}
	if session, ok := c.sessions[sk]; ok {
		return session, nil
	}
	session, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[sk] = session
	return session, nil
}

// Close scrubs every plaintext DEK held by the cache.
func (c *SessionCache) Close() {
	for _, session := range c.sessions {
		session.Close()
	}
}

func fieldAAD(scope, subjectID, field string) []byte {
	return []byte(fmt.Sprintf("field:%s:%s:%s", scope, subjectID, field))
}

// EncodeField encrypts plaintext using the active key for scope/subjectID.
// It never creates a key and fails if the active key is missing or destroyed.
func (k *Keys) EncodeField(
	ctx context.Context,
	db eventsalsaenc.DBTX,
	sessions *SessionCache,
	scope, subjectID, field, plaintext string,
) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key, err := k.Store.GetActiveKey(ctx, db, scope, subjectID)
	if err != nil {
		return "", err
	}
	return k.EncodeFieldWithKey(ctx, sessions, key, subjectID, field, plaintext)
}

// EncodeFieldWithKey encrypts plaintext using an already loaded active key.
func (k *Keys) EncodeFieldWithKey(
	ctx context.Context,
	sessions *SessionCache,
	key *encryption.EncryptedKey,
	subjectID, field, plaintext string,
) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	session, err := sessions.Get(ctx, key)
	if err != nil {
		return "", err
	}
	ciphertext, err := session.EncryptString(plaintext, fieldAAD(key.Scope, subjectID, field))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("v%d:%s", key.KeyVersion, ciphertext), nil
}

// DecodeField decrypts an encoded field value, zero-redacting missing erasable keys.
func (k *Keys) DecodeField(
	ctx context.Context,
	db eventsalsaenc.DBTX,
	sessions *SessionCache,
	scope, subjectID, field, encoded string,
) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if _, _, err := parseEncodedField(encoded); err != nil {
		return "", err
	}
	key, err := k.Store.GetActiveKey(ctx, db, scope, subjectID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return "", nil
		}
		return "", err
	}
	return k.DecodeErasableWithKey(ctx, sessions, key, subjectID, field, encoded)
}

// DecodeErasableWithKey decrypts using an already loaded key, zero-redacting missing values.
func (k *Keys) DecodeErasableWithKey(
	ctx context.Context,
	sessions *SessionCache,
	key *encryption.EncryptedKey,
	subjectID, field, encoded string,
) (string, error) {
	if encoded == "" || key == nil {
		return "", nil
	}
	_, ciphertext, err := parseEncodedField(encoded)
	if err != nil {
		return "", err
	}
	session, err := sessions.Get(ctx, key)
	if err != nil {
		return "", err
	}
	return session.DecryptString(ciphertext, fieldAAD(key.Scope, subjectID, field))
}

func parseEncodedField(encoded string) (int, string, error) {
	if !strings.HasPrefix(encoded, "v") {
		return 0, "", fmt.Errorf("encryption: malformed field prefix")
	}
	rest := encoded[1:]
	versionRaw, ciphertext, ok := strings.Cut(rest, ":")
	if !ok {
		return 0, "", fmt.Errorf("encryption: malformed field separator")
	}
	version, err := strconv.Atoi(versionRaw)
	if err != nil || version <= 0 {
		return 0, "", fmt.Errorf("encryption: malformed key version")
	}
	return version, ciphertext, nil
}
