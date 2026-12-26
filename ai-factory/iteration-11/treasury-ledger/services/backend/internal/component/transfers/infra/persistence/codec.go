package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

const (
	// DEKScopeTransfer is the scope used for rotatable transfer banking detail DEKs.
	DEKScopeTransfer = "transfer"
	// StreamTypeTransfer is the event store stream type for Transfer aggregates.
	StreamTypeTransfer = "Transfer"
)

// EncryptedFieldWire stores version-pinned ciphertext for a rotatable encrypted field.
type EncryptedFieldWire struct {
	KeyVersion int    `json:"kv"`
	Ciphertext []byte `json:"ct"`
}

// SessionCache caches opened envelope sessions for the lifetime of a single codec batch.
type SessionCache struct {
	mu       sync.Mutex
	env      *envelope.Envelope
	sessions map[string]*envelope.Session
}

// NewSessionCache returns a stack-scoped SessionCache.
func NewSessionCache(env *envelope.Envelope) *SessionCache {
	return &SessionCache{
		env:      env,
		sessions: make(map[string]*envelope.Session),
	}
}

func (c *SessionCache) getOrOpen(ctx context.Context, key *encryption.EncryptedKey) (*envelope.Session, error) {
	id := fmt.Sprintf("%s|%s|%d", key.Scope, key.ScopeID, key.KeyVersion)
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.sessions[id]; ok {
		return s, nil
	}
	s, err := c.env.OpenSession(ctx, key)
	if err != nil {
		return nil, err
	}
	c.sessions[id] = s
	return s, nil
}

// Close scrubs and releases all opened envelope sessions.
func (c *SessionCache) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, s := range c.sessions {
		s.Close()
		delete(c.sessions, k)
	}
}

// CodecDeps carries the explicit transaction/connection handle and stack-scoped session cache.
type CodecDeps struct {
	DBTX     cqrspostgres.DBTX
	KeyStore *encpg.Store
	Sessions *SessionCache
}

func makeFieldAAD(streamType, streamID, field string) []byte {
	return []byte(fmt.Sprintf("%s:%s:%s", streamType, streamID, field))
}

// NewTransferEventCodec builds the generated eventmap-gen Codec wired with rotatable envelope encryption.
func NewTransferEventCodec() (*Codec[CodecDeps], error) {
	encrypt := func(field string) func(context.Context, CodecDeps, string, string, eventsv1.TransferInitiated, string) (json.RawMessage, error) {
		return func(ctx context.Context, dep CodecDeps, streamType, streamID string, _ eventsv1.TransferInitiated, val string) (json.RawMessage, error) {
			key, err := dep.KeyStore.GetActiveKey(ctx, dep.DBTX, DEKScopeTransfer, streamID)
			if err != nil {
				return nil, fmt.Errorf("get active dek for transfer %s: %w", streamID, err)
			}
			sess, err := dep.Sessions.getOrOpen(ctx, key)
			if err != nil {
				return nil, fmt.Errorf("open session for transfer %s: %w", streamID, err)
			}
			ct, err := sess.Encrypt([]byte(val), makeFieldAAD(streamType, streamID, field))
			if err != nil {
				return nil, fmt.Errorf("encrypt %s: %w", field, err)
			}
			return json.Marshal(EncryptedFieldWire{
				KeyVersion: key.KeyVersion,
				Ciphertext: ct,
			})
		}
	}

	decrypt := func(field string) func(context.Context, CodecDeps, store.PersistedEvent, json.RawMessage) (string, error) {
		return func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
			var wire EncryptedFieldWire
			if err := json.Unmarshal(raw, &wire); err != nil {
				return "", fmt.Errorf("decode encrypted %s wire: %w", field, err)
			}
			key, err := dep.KeyStore.GetKey(ctx, dep.DBTX, DEKScopeTransfer, pe.StreamID, wire.KeyVersion)
			if err != nil {
				return "", fmt.Errorf("get dek v%d for transfer %s: %w", wire.KeyVersion, pe.StreamID, err)
			}
			sess, err := dep.Sessions.getOrOpen(ctx, key)
			if err != nil {
				return "", fmt.Errorf("open session for transfer %s: %w", pe.StreamID, err)
			}
			pt, err := sess.Decrypt(wire.Ciphertext, makeFieldAAD(pe.StreamType, pe.StreamID, field))
			if err != nil {
				return "", fmt.Errorf("decrypt %s: %w", field, err)
			}
			return string(pt), nil
		}
	}

	return NewCodec(CustomCodecs[CodecDeps]{
		TransferInitiatedV1AccountNumber: FieldCodec[CodecDeps, eventsv1.TransferInitiated, string]{
			Encode: encrypt("account_number"),
			Decode: decrypt("account_number"),
		},
		TransferInitiatedV1RoutingNumber: FieldCodec[CodecDeps, eventsv1.TransferInitiated, string]{
			Encode: encrypt("routing_number"),
			Decode: decrypt("routing_number"),
		},
	})
}

// EventCodecAdapter adapts the generated Codec[CodecDeps] to cqrspostgres.EventCodec[any].
type EventCodecAdapter struct {
	codec    *Codec[CodecDeps]
	keyStore *encpg.Store
	env      *envelope.Envelope
}

// NewEventCodecAdapter creates a new EventCodecAdapter.
func NewEventCodecAdapter(codec *Codec[CodecDeps], keyStore *encpg.Store, env *envelope.Envelope) *EventCodecAdapter {
	return &EventCodecAdapter{
		codec:    codec,
		keyStore: keyStore,
		env:      env,
	}
}

// Encode serializes and encrypts domain events using the active transaction/connection handle.
func (a *EventCodecAdapter) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(a.env)
	defer sessions.Close()
	dep := CodecDeps{DBTX: db, KeyStore: a.keyStore, Sessions: sessions}

	out := make([]store.Event, 0, len(events))
	for _, ev := range events {
		se, err := a.codec.Encode(ctx, dep, streamType, streamID, ev)
		if err != nil {
			return nil, err
		}
		out = append(out, se)
	}
	return out, nil
}

// Decode decrypts and deserializes persisted events using the active transaction/connection handle.
func (a *EventCodecAdapter) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(a.env)
	defer sessions.Close()
	dep := CodecDeps{DBTX: db, KeyStore: a.keyStore, Sessions: sessions}

	out := make([]any, 0, len(events))
	for _, pe := range events {
		ev, err := a.codec.Decode(ctx, dep, pe)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}
