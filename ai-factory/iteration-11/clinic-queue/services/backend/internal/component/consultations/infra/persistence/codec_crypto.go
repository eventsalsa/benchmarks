package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DEKScopePatient references the shared patient-scoped erasable DEK owned by reception.
// Consultations ONLY reads or checks destruction status; it never creates or destroys keys.
const DEKScopePatient = "reception.patient"

// DBTX abstracts pgx.Tx and *pgxpool.Pool for explicit transaction passing.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SessionCache memoizes unwrapped *envelope.Session objects for a single batch call.
type SessionCache struct {
	mu       sync.Mutex
	keyStore *encpostgres.Store
	env      *envelope.Envelope
	sessions map[string]*envelope.Session
}

// NewSessionCache creates a stack-scoped session cache.
func NewSessionCache(keyStore *encpostgres.Store, env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		keyStore: keyStore,
		env:      env,
		sessions: make(map[string]*envelope.Session),
	}
}

// GetActiveSession returns an unwrapped active DEK session for (scope, scopeID).
func (c *SessionCache) GetActiveSession(ctx context.Context, db DBTX, scope, scopeID string) (*envelope.Session, error) {
	key := scope + ":" + scopeID
	c.mu.Lock()
	if s, ok := c.sessions[key]; ok {
		c.mu.Unlock()
		return s, nil
	}
	c.mu.Unlock()

	ek, err := c.keyStore.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		return nil, err
	}
	sess, err := c.env.OpenSession(ctx, ek)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if existing, ok := c.sessions[key]; ok {
		c.mu.Unlock()
		sess.Close()
		return existing, nil
	}
	c.sessions[key] = sess
	c.mu.Unlock()
	return sess, nil
}

// Close scrubs and releases all opened sessions.
func (c *SessionCache) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, s := range c.sessions {
		s.Close()
		delete(c.sessions, k)
	}
}

// CryptoDep carries explicit DBTX and SessionCache into eventmap-gen codecs.
type CryptoDep struct {
	DB       DBTX
	Sessions *SessionCache
}

// Crypto provides read/encrypt/decrypt operations using the shared patient DEK scope.
type Crypto struct {
	KeyStore *encpostgres.Store
	Env      *envelope.Envelope
}

// NewCrypto constructs a Crypto helper for consultations.
func NewCrypto(keyStore *encpostgres.Store, env *envelope.Envelope) *Crypto {
	return &Crypto{KeyStore: keyStore, Env: env}
}

func fieldAAD(scopeID, field string) []byte {
	return []byte(DEKScopePatient + ":" + scopeID + ":" + field)
}

// EncryptBytes encrypts plaintext bytes under the patient's active erasable DEK.
func (c *Crypto) EncryptBytes(ctx context.Context, db DBTX, sessions *SessionCache, patientID, field, plaintext string) ([]byte, error) {
	if plaintext == "" {
		return nil, nil
	}
	sess, err := sessions.GetActiveSession(ctx, db, DEKScopePatient, patientID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			destroyed, derr := c.KeyStore.IsDestroyed(ctx, db, DEKScopePatient, patientID)
			if derr == nil && destroyed {
				return nil, encryption.ErrKeyDestroyed
			}
		}
		return nil, fmt.Errorf("consultations encrypt %s: %w", field, err)
	}
	return sess.Encrypt([]byte(plaintext), fieldAAD(patientID, field))
}

// DecryptBytes decrypts ciphertext bytes under the patient's active erasable DEK.
// On ErrKeyNotFound, returns "" so erased patients keep consultation history readable.
func (c *Crypto) DecryptBytes(ctx context.Context, db DBTX, sessions *SessionCache, patientID, field string, ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	sess, err := sessions.GetActiveSession(ctx, db, DEKScopePatient, patientID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return "", nil
		}
		return "", fmt.Errorf("consultations decrypt %s: %w", field, err)
	}
	pt, err := sess.Decrypt(ciphertext, fieldAAD(patientID, field))
	if err != nil {
		return "", fmt.Errorf("consultations decrypt %s: %w", field, err)
	}
	return string(pt), nil
}

// EncryptJSON encrypts a string field into a JSON string containing base64 ciphertext.
func (c *Crypto) EncryptJSON(ctx context.Context, dep CryptoDep, patientID, field, val string) (json.RawMessage, error) {
	if val == "" {
		return json.RawMessage(`""`), nil
	}
	sess, err := dep.Sessions.GetActiveSession(ctx, dep.DB, DEKScopePatient, patientID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			destroyed, derr := c.KeyStore.IsDestroyed(ctx, dep.DB, DEKScopePatient, patientID)
			if derr == nil && destroyed {
				return nil, encryption.ErrKeyDestroyed
			}
		}
		return nil, fmt.Errorf("consultations encode %s: %w", field, err)
	}
	ct, err := sess.EncryptString(val, fieldAAD(patientID, field))
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(ct)
	return json.RawMessage(raw), err
}

// DecryptJSON decrypts a JSON string containing base64 ciphertext; returns "" when DEK is missing/erased.
func (c *Crypto) DecryptJSON(ctx context.Context, dep CryptoDep, patientID, field string, raw json.RawMessage) (string, error) {
	var ct string
	if err := json.Unmarshal(raw, &ct); err != nil {
		return "", err
	}
	if ct == "" {
		return "", nil
	}
	sess, err := dep.Sessions.GetActiveSession(ctx, dep.DB, DEKScopePatient, patientID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return "", nil
		}
		return "", fmt.Errorf("consultations decode %s: %w", field, err)
	}
	return sess.DecryptString(ct, fieldAAD(patientID, field))
}
