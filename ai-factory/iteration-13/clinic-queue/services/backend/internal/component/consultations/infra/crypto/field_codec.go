package crypto

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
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
	key, err := d.KeyStore.GetActiveKey(ctx, d.DBTX, ScopePatientData, subjectID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("get active key for patient: %w", err)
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
	key, err := d.KeyStore.GetActiveKey(ctx, d.DBTX, ScopePatientData, subjectID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		destroyed, dErr := d.KeyStore.IsDestroyed(ctx, d.DBTX, ScopePatientData, subjectID)
		if dErr != nil {
			return "", fmt.Errorf("check key tombstone for patient: %w", dErr)
		}
		if destroyed {
			return "", nil
		}
		return "", fmt.Errorf("missing active key for non-erased patient: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("get active key for patient: %w", err)
	}
	sess, err := d.Sessions.Open(ctx, key)
	if err != nil {
		return "", fmt.Errorf("open session: %w", err)
	}
	return sess.DecryptString(ciphertext, aad)
}

// DecryptBytes decrypts raw ciphertext bytes under subjectID's active erasable DEK.
// Returns nil, nil ONLY when the DEK has been destroyed (tombstoned); fails loudly on missing non-erased keys.
func DecryptBytes(ctx context.Context, d CodecDeps, subjectID string, ciphertext, aad []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, nil
	}
	key, err := d.KeyStore.GetActiveKey(ctx, d.DBTX, ScopePatientData, subjectID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		destroyed, dErr := d.KeyStore.IsDestroyed(ctx, d.DBTX, ScopePatientData, subjectID)
		if dErr != nil {
			return nil, fmt.Errorf("check key tombstone for patient: %w", dErr)
		}
		if destroyed {
			return nil, nil
		}
		return nil, fmt.Errorf("missing active key for non-erased patient: %w", err)
	}
	if err != nil {
		return nil, fmt.Errorf("get active key for patient: %w", err)
	}
	sess, err := d.Sessions.Open(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}
	return sess.Decrypt(ciphertext, aad)
}

// EncodeErasableJSON encrypts plaintext and wraps it as JSON.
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

// EncodeOptionalErasableJSON encrypts an optional string pointer (preserving JSON null).
func EncodeOptionalErasableJSON(ctx context.Context, d CodecDeps, subjectID string, val *string, aad []byte) (json.RawMessage, error) {
	if val == nil {
		return json.RawMessage("null"), nil
	}
	return EncodeErasableJSON(ctx, d, subjectID, *val, aad)
}

// DecodeOptionalErasableJSON decrypts an optional JSON ciphertext string (redacting to nil if key was shredded).
func DecodeOptionalErasableJSON(ctx context.Context, d CodecDeps, subjectID string, raw json.RawMessage, aad []byte) (*string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	val, err := DecodeErasableJSON(ctx, d, subjectID, raw, aad)
	if err != nil {
		return nil, err
	}
	if val == "" {
		return nil, nil
	}
	return &val, nil
}
