package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
)

// EntityScopePatron is the DEK scope used for patron-scoped outbox payloads.
const EntityScopePatron = "patron"

// OutboxCrypto manages entity-scoped DEKs and encrypts or decrypts outbox payloads.
type OutboxCrypto struct {
	pool    *pgxpool.Pool
	store   *encryptionpostgres.Store
	env     *envelope.Envelope
	caching *kek.CachingKeyring
}

// NewOutboxCrypto creates an OutboxCrypto over the shared pool and envelope.
func NewOutboxCrypto(
	pool *pgxpool.Pool,
	store *encryptionpostgres.Store,
	env *envelope.Envelope,
	caching *kek.CachingKeyring,
) *OutboxCrypto {
	return &OutboxCrypto{
		pool:    pool,
		store:   store,
		env:     env,
		caching: caching,
	}
}

// EnsureEntityKey returns the active DEK for scope/scopeID, creating version 1 lazily when absent.
func (c *OutboxCrypto) EnsureEntityKey(
	ctx context.Context,
	tx pgx.Tx,
	scope string,
	scopeID string,
) (*encryption.EncryptedKey, error) {
	key, err := c.store.GetActiveKey(ctx, tx, scope, scopeID)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, encryption.ErrKeyNotFound) {
		return nil, err
	}
	destroyed, err := c.store.IsDestroyed(ctx, tx, scope, scopeID)
	if err != nil {
		return nil, err
	}
	if destroyed {
		return nil, encryption.ErrKeyDestroyed
	}
	key, err = c.store.CreateKey(ctx, tx, scope, scopeID)
	if err == nil {
		return key, nil
	}
	if errors.Is(err, encryption.ErrKeyExists) {
		return c.store.GetActiveKey(ctx, tx, scope, scopeID)
	}
	return nil, err
}

// EncryptEntity encrypts plaintext under the entity's stateful DEK and returns its key version.
func (c *OutboxCrypto) EncryptEntity(
	ctx context.Context,
	tx pgx.Tx,
	scope string,
	scopeID string,
	plaintext []byte,
	aad []byte,
) ([]byte, int, error) {
	key, err := c.EnsureEntityKey(ctx, tx, scope, scopeID)
	if err != nil {
		return nil, 0, err
	}
	ciphertext, err := c.env.Encrypt(ctx, key, plaintext, aad)
	if err != nil {
		return nil, 0, err
	}
	return ciphertext, key.KeyVersion, nil
}

// DecryptEntity decrypts ciphertext using a pinned DEK version and detects destroyed keys.
func (c *OutboxCrypto) DecryptEntity(
	ctx context.Context,
	scope string,
	scopeID string,
	keyVersion int,
	ciphertext []byte,
	aad []byte,
) ([]byte, error) {
	key, err := c.store.GetKey(ctx, c.pool, scope, scopeID, keyVersion)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyNotFound) {
			destroyed, tombstoneErr := c.store.IsDestroyed(ctx, c.pool, scope, scopeID)
			if tombstoneErr != nil {
				return nil, tombstoneErr
			}
			if destroyed {
				return nil, encryption.ErrKeyDestroyed
			}
		}
		return nil, err
	}
	return c.env.Decrypt(ctx, key, ciphertext, aad)
}

// DestroyEntityKeys records an erasure tombstone, deletes all DEK versions, and scrubs the cache.
func (c *OutboxCrypto) DestroyEntityKeys(ctx context.Context, scope string, scopeID string) error {
	if err := c.store.DestroyKeys(ctx, c.pool, scope, scopeID); err != nil {
		return err
	}
	if c.caching != nil {
		c.caching.Invalidate()
	}
	return nil
}
