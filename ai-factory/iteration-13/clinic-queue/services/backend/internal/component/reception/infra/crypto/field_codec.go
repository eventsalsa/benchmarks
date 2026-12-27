package crypto

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
)

// CodecDeps carries the transaction-scoped DBTX and stack-scoped SessionCache for field codecs.
type CodecDeps struct {
	DBTX     cqrspostgres.DBTX
	KeyStore *encpostgres.Store
	Sessions *SessionCache
}

// EncryptString encrypts plaintext under subjectID's active erasable DEK.
// Never falls back to CreateKey on ErrKeyNotFound.
func EncryptString(ctx context.Context, d CodecDeps, subjectID, plaintext string, aad []byte) (string, error) {
	key, err := d.KeyStore.GetActiveKey(ctx, d.DBTX, ScopePatientPII, subjectID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("get active key for subject: %w", err)
	}
	sess, err := d.Sessions.Open(ctx, key)
	if err != nil {
		return "", fmt.Errorf("open session: %w", err)
	}
	return sess.EncryptString(plaintext, aad)
}

// DecryptString decrypts ciphertext under subjectID's active erasable DEK.
// Returns "", nil ONLY when the DEK has been destroyed (tombstoned); fails loudly on missing non-erased keys.
func DecryptString(ctx context.Context, d CodecDeps, subjectID, ciphertext string, aad []byte) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	key, err := d.KeyStore.GetActiveKey(ctx, d.DBTX, ScopePatientPII, subjectID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		destroyed, dErr := d.KeyStore.IsDestroyed(ctx, d.DBTX, ScopePatientPII, subjectID)
		if dErr != nil {
			return "", fmt.Errorf("check key tombstone for subject: %w", dErr)
		}
		if destroyed {
			return "", nil
		}
		return "", fmt.Errorf("missing active key for non-erased subject: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("get active key for subject: %w", err)
	}
	sess, err := d.Sessions.Open(ctx, key)
	if err != nil {
		return "", fmt.Errorf("open session: %w", err)
	}
	return sess.DecryptString(ciphertext, aad)
}

// EncodeErasableJSON encrypts plaintext and wraps it as a JSON string for eventmap-gen custom codecs.
func EncodeErasableJSON(ctx context.Context, d CodecDeps, subjectID, plaintext string, aad []byte) (json.RawMessage, error) {
	ct, err := EncryptString(ctx, d, subjectID, plaintext, aad)
	if err != nil {
		return nil, err
	}
	return json.Marshal(ct)
}

// DecodeErasableJSON unwraps a JSON ciphertext string and decrypts it (returning "" if key was shredded).
func DecodeErasableJSON(ctx context.Context, d CodecDeps, subjectID string, raw json.RawMessage, aad []byte) (string, error) {
	var ct string
	if err := json.Unmarshal(raw, &ct); err != nil {
		return "", fmt.Errorf("unmarshal ciphertext: %w", err)
	}
	return DecryptString(ctx, d, subjectID, ct, aad)
}

// DecryptOptionalPtr decrypts a nullable ciphertext pointer using a stack-scoped SessionCache.
func DecryptOptionalPtr(ctx context.Context, env *envelope.Envelope, ks *encpostgres.Store, db cqrspostgres.DBTX, sessions *SessionCache, subjectID string, ct *string, aad []byte) (*string, error) {
	if ct == nil || *ct == "" {
		return nil, nil
	}
	val, err := DecryptString(ctx, CodecDeps{DBTX: db, KeyStore: ks, Sessions: sessions}, subjectID, *ct, aad)
	if err != nil {
		return nil, err
	}
	if val == "" {
		return nil, nil
	}
	return &val, nil
}
