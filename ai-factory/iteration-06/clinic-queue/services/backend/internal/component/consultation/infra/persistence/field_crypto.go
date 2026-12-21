package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
)

// PatientScope is the subject DEK scope owned by reception.RegisterPatient.
const PatientScope = "patient"

// EncryptStringWithActiveKey encrypts plaintext with the subject's active DEK.
// It never creates keys; a missing or destroyed key is returned to the caller.
func EncryptStringWithActiveKey(
	ctx context.Context,
	db DBTX,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	sessions *SessionCache,
	scope string,
	scopeID string,
	plaintext string,
) (string, int, error) {
	key, err := keys.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		return "", 0, err
	}
	session, err := sessions.Open(ctx, env, key)
	if err != nil {
		return "", 0, err
	}
	ciphertext, err := session.EncryptString(plaintext, nil)
	if err != nil {
		return "", 0, err
	}
	return ciphertext, key.KeyVersion, nil
}

// EncryptBytesWithActiveKey encrypts raw bytes with the subject's active DEK.
func EncryptBytesWithActiveKey(
	ctx context.Context,
	db DBTX,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	sessions *SessionCache,
	scope string,
	scopeID string,
	plaintext []byte,
) ([]byte, int, error) {
	key, err := keys.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		return nil, 0, err
	}
	session, err := sessions.Open(ctx, env, key)
	if err != nil {
		return nil, 0, err
	}
	ciphertext, err := session.Encrypt(plaintext, nil)
	if err != nil {
		return nil, 0, err
	}
	return ciphertext, key.KeyVersion, nil
}

// DecryptStringWithActiveKey decrypts ciphertext with the subject's active DEK.
func DecryptStringWithActiveKey(
	ctx context.Context,
	db DBTX,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	sessions *SessionCache,
	scope string,
	scopeID string,
	ciphertext string,
) (string, error) {
	key, err := keys.GetActiveKey(ctx, db, scope, scopeID)
	if err != nil {
		return "", err
	}
	session, err := sessions.Open(ctx, env, key)
	if err != nil {
		return "", err
	}
	return session.DecryptString(ciphertext, nil)
}

// DecryptStringWithKeyVersion decrypts ciphertext with the pinned key version.
func DecryptStringWithKeyVersion(
	ctx context.Context,
	db DBTX,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	sessions *SessionCache,
	scope string,
	scopeID string,
	keyVersion int,
	ciphertext string,
) (string, error) {
	key, err := keys.GetKey(ctx, db, scope, scopeID, keyVersion)
	if err != nil {
		return "", err
	}
	session, err := sessions.Open(ctx, env, key)
	if err != nil {
		return "", err
	}
	return session.DecryptString(ciphertext, nil)
}

// DecryptBytesWithKeyVersion decrypts raw column ciphertext with a pinned key version.
func DecryptBytesWithKeyVersion(
	ctx context.Context,
	db DBTX,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	sessions *SessionCache,
	scope string,
	scopeID string,
	keyVersion int,
	ciphertext []byte,
) ([]byte, error) {
	key, err := keys.GetKey(ctx, db, scope, scopeID, keyVersion)
	if err != nil {
		return nil, err
	}
	session, err := sessions.Open(ctx, env, key)
	if err != nil {
		return nil, err
	}
	return session.Decrypt(ciphertext, nil)
}

// IsKeyDestroyed reports whether an erasure tombstone exists for the subject scope.
func IsKeyDestroyed(ctx context.Context, db DBTX, scope, scopeID string) (bool, error) {
	var found int
	err := db.QueryRow(
		ctx,
		`SELECT 1 FROM infrastructure.encryption_keys_tombstones WHERE scope = $1 AND scope_id = $2`,
		scope,
		scopeID,
	).Scan(&found)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return false, err
}
