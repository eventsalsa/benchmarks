package persistence

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	eventsalsaenc "eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
)

const (
	// EncryptionScope is the subject scope for transfer banking details.
	EncryptionScope = "transfers.transfer"
)

// EncryptionDeps carries explicit transaction and keystore dependencies to generated field codecs.
type EncryptionDeps struct {
	DB       cqrspostgres.DBTX
	Keys     *encryptionpostgres.Store
	Env      *envelope.Envelope
	Scope    string
	Sessions *SessionCache
}

type sessionKey struct {
	scope      string
	scopeID    string
	keyVersion int
}

// SessionCache keeps unwrapped DEK sessions scoped to one event-codec batch.
type SessionCache struct {
	env      *envelope.Envelope
	mu       sync.Mutex
	sessions map[sessionKey]*envelope.Session
}

// NewSessionCache creates a batch-scoped DEK session cache.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{env: env, sessions: make(map[sessionKey]*envelope.Session)}
}

// GetOrOpen returns a cached session or opens and caches one for the key.
func (c *SessionCache) GetOrOpen(ctx context.Context, key *eventsalsaenc.EncryptedKey) (*envelope.Session, error) {
	sKey := sessionKey{scope: key.Scope, scopeID: key.ScopeID, keyVersion: key.KeyVersion}
	c.mu.Lock()
	if sess, ok := c.sessions[sKey]; ok {
		c.mu.Unlock()
		return sess, nil
	}
	c.mu.Unlock()

	sess, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.sessions[sKey]; ok {
		sess.Close()
		return existing, nil
	}
	c.sessions[sKey] = sess
	return sess, nil
}

// Close scrubs every open DEK session.
func (c *SessionCache) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, sess := range c.sessions {
		sess.Close()
	}
	c.sessions = nil
}

type encryptedField struct {
	KeyVersion int    `json:"kv"`
	Ciphertext string `json:"ct"`
}

func encryptField(ctx context.Context, dep EncryptionDeps, streamType, streamID, fieldName string, value string) (json.RawMessage, error) {
	key, err := dep.Keys.GetActiveKey(ctx, dep.DB, dep.Scope, streamID)
	if err != nil {
		return nil, err
	}
	sess, err := dep.Sessions.GetOrOpen(ctx, key)
	if err != nil {
		return nil, err
	}
	aad := fieldAAD(streamType, streamID, fieldName, key.KeyVersion)
	ciphertext, err := sess.EncryptString(value, aad)
	if err != nil {
		return nil, err
	}
	return json.Marshal(encryptedField{KeyVersion: key.KeyVersion, Ciphertext: ciphertext})
}

func decryptField(ctx context.Context, dep EncryptionDeps, pe store.PersistedEvent, fieldName string, raw json.RawMessage) (string, error) {
	var envelopeValue encryptedField
	if err := json.Unmarshal(raw, &envelopeValue); err != nil {
		return "", fmt.Errorf("decode encrypted field %s: %w", fieldName, err)
	}
	if envelopeValue.KeyVersion <= 0 || envelopeValue.Ciphertext == "" {
		return "", fmt.Errorf("decode encrypted field %s: invalid envelope: %w", fieldName, eventsalsaenc.ErrDecryption)
	}
	key, err := dep.Keys.GetKey(ctx, dep.DB, dep.Scope, pe.StreamID, envelopeValue.KeyVersion)
	if err != nil {
		return "", err
	}
	sess, err := dep.Sessions.GetOrOpen(ctx, key)
	if err != nil {
		return "", err
	}
	aad := fieldAAD(pe.StreamType, pe.StreamID, fieldName, envelopeValue.KeyVersion)
	return sess.DecryptString(envelopeValue.Ciphertext, aad)
}

func fieldAAD(streamType, streamID, fieldName string, keyVersion int) []byte {
	return []byte(strings.Join([]string{streamType, streamID, fieldName, strconv.Itoa(keyVersion)}, "|"))
}

func newTransferCustomCodecs() CustomCodecs[EncryptionDeps] {
	field := func(name string) FieldCodec[EncryptionDeps, transferCreatedEvent, string] {
		return FieldCodec[EncryptionDeps, transferCreatedEvent, string]{
			Encode: func(ctx context.Context, dep EncryptionDeps, streamType, streamID string, _ transferCreatedEvent, val string) (json.RawMessage, error) {
				return encryptField(ctx, dep, streamType, streamID, name, val)
			},
			Decode: func(ctx context.Context, dep EncryptionDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decryptField(ctx, dep, pe, name, raw)
			},
		}
	}
	return CustomCodecs[EncryptionDeps]{
		TransferCreatedV1SourceAccountHolder:      field("source_account_holder"),
		TransferCreatedV1SourceAccountNumber:      field("source_account_number"),
		TransferCreatedV1SourceBankCode:           field("source_bank_code"),
		TransferCreatedV1DestinationAccountHolder: field("destination_account_holder"),
		TransferCreatedV1DestinationAccountNumber: field("destination_account_number"),
		TransferCreatedV1DestinationBankCode:      field("destination_bank_code"),
	}
}

// transferSnapshotTransformer encrypts the compressed snapshot payload under the transfer DEK.
type transferSnapshotTransformer struct {
	keys  *encryptionpostgres.Store
	env   *envelope.Envelope
	scope string
}

// NewTransferSnapshotTransformers returns the ordered snapshot transformer chain.
func NewTransferSnapshotTransformers(keys *encryptionpostgres.Store, env *envelope.Envelope) []snapshot.PayloadTransformer {
	return []snapshot.PayloadTransformer{
		snapshot.Gzip(),
		&transferSnapshotTransformer{keys: keys, env: env, scope: EncryptionScope},
	}
}

func (t *transferSnapshotTransformer) Transform(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
	key, err := t.keys.GetActiveKey(ctx, tx, t.scope, meta.StreamID)
	if err != nil {
		return nil, err
	}
	sess, err := t.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	if key.KeyVersion <= 0 || key.KeyVersion > math.MaxUint32 {
		return nil, snapshot.ErrCorruptSnapshot
	}
	ciphertext, err := sess.Encrypt(payload, snapshotAAD(meta, key.KeyVersion))
	if err != nil {
		return nil, err
	}
	out := make([]byte, 4+len(ciphertext))
	keyVersion := key.KeyVersion
	binary.BigEndian.PutUint32(out[:4], uint32(keyVersion))
	copy(out[4:], ciphertext)
	return out, nil
}

func (t *transferSnapshotTransformer) Restore(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, stored []byte) ([]byte, error) {
	if len(stored) < 5 {
		return nil, snapshot.ErrCorruptSnapshot
	}
	keyVersion := int(binary.BigEndian.Uint32(stored[:4]))
	if keyVersion <= 0 {
		return nil, snapshot.ErrCorruptSnapshot
	}
	key, err := t.keys.GetKey(ctx, tx, t.scope, meta.StreamID, keyVersion)
	if err != nil {
		return nil, err
	}
	sess, err := t.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	return sess.Decrypt(stored[4:], snapshotAAD(meta, keyVersion))
}

func snapshotAAD(meta snapshot.PayloadMeta, keyVersion int) []byte {
	return []byte(strings.Join([]string{
		meta.StreamType,
		meta.StreamID,
		strconv.FormatInt(meta.StreamVersion, 10),
		strconv.Itoa(keyVersion),
	}, "|"))
}
