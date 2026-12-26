package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
)

// NewEncryptedSnapshotTransformer returns a snapshot.PayloadTransformer that encrypts
// already-compressed snapshot payloads using the transfer's rotatable DEK.
// Always register transformers in [snapshot.Gzip(), encryptTransformer] order.
func NewEncryptedSnapshotTransformer(keyStore *encpg.Store, env *envelope.Envelope) snapshot.PayloadTransformer {
	return snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, plaintext []byte) ([]byte, error) {
			key, err := keyStore.GetActiveKey(ctx, tx, DEKScopeTransfer, meta.StreamID)
			if err != nil {
				return nil, fmt.Errorf("snapshot get active dek for %s: %w", meta.StreamID, err)
			}
			sess, err := env.OpenSession(ctx, key)
			if err != nil {
				return nil, fmt.Errorf("snapshot open session: %w", err)
			}
			defer sess.Close()
			aad := makeFieldAAD(meta.StreamType, meta.StreamID, "snapshot")
			ct, err := sess.Encrypt(plaintext, aad)
			if err != nil {
				return nil, fmt.Errorf("snapshot encrypt: %w", err)
			}
			return json.Marshal(EncryptedFieldWire{
				KeyVersion: key.KeyVersion,
				Ciphertext: ct,
			})
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, stored []byte) ([]byte, error) {
			var wire EncryptedFieldWire
			if err := json.Unmarshal(stored, &wire); err != nil {
				return nil, fmt.Errorf("snapshot decode wire: %w", err)
			}
			key, err := keyStore.GetKey(ctx, tx, DEKScopeTransfer, meta.StreamID, wire.KeyVersion)
			if err != nil {
				return nil, fmt.Errorf("snapshot get dek v%d for %s: %w", wire.KeyVersion, meta.StreamID, err)
			}
			sess, err := env.OpenSession(ctx, key)
			if err != nil {
				return nil, fmt.Errorf("snapshot open session: %w", err)
			}
			defer sess.Close()
			aad := makeFieldAAD(meta.StreamType, meta.StreamID, "snapshot")
			return sess.Decrypt(wire.Ciphertext, aad)
		},
	)
}
