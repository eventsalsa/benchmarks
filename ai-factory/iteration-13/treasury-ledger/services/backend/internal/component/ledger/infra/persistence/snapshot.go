package persistence

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
)

const keyVersionHeaderLen = 4

// NewSnapshotTransformers returns the ordered [Gzip, encrypt] transformer chain
// using rotatable version-pinned envelope encryption.
func NewSnapshotTransformers(env *envelope.Envelope, keyStore *encpostgres.Store, scope string) ([]snapshot.PayloadTransformer, error) {
	if env == nil || keyStore == nil {
		return nil, fmt.Errorf("snapshot transformers: env and keyStore must not be nil")
	}
	gz, err := snapshot.Gzip()
	if err != nil {
		return nil, err
	}
	encTF := snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, plaintext []byte) ([]byte, error) {
			key, err := keyStore.GetActiveKey(ctx, tx, scope, meta.StreamID)
			if errors.Is(err, encryption.ErrKeyNotFound) {
				key, err = keyStore.CreateKey(ctx, tx, scope, meta.StreamID)
				if errors.Is(err, encryption.ErrKeyExists) {
					key, err = keyStore.GetActiveKey(ctx, tx, scope, meta.StreamID)
				}
			}
			if err != nil {
				return nil, fmt.Errorf("snapshot load active key %s/%s: %w", scope, meta.StreamID, err)
			}
			aad, err := messaging.BuildAAD(meta.StreamID, meta.StreamType, bcName)
			if err != nil {
				return nil, err
			}
			ct, err := env.Encrypt(ctx, key, plaintext, aad)
			if err != nil {
				return nil, fmt.Errorf("snapshot encrypt %s/%s: %w", scope, meta.StreamID, err)
			}
			if key.KeyVersion <= 0 || key.KeyVersion > math.MaxUint32 {
				return nil, fmt.Errorf("snapshot key version out of range: %d", key.KeyVersion)
			}
			out := make([]byte, keyVersionHeaderLen+len(ct))
			binary.BigEndian.PutUint32(out[:keyVersionHeaderLen], uint32(key.KeyVersion))
			copy(out[keyVersionHeaderLen:], ct)
			return out, nil
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, ciphertext []byte) ([]byte, error) {
			if len(ciphertext) <= keyVersionHeaderLen {
				return nil, fmt.Errorf("snapshot ciphertext truncated for %s/%s", scope, meta.StreamID)
			}
			kv := int(binary.BigEndian.Uint32(ciphertext[:keyVersionHeaderLen]))
			key, err := keyStore.GetKey(ctx, tx, scope, meta.StreamID, kv)
			if err != nil {
				return nil, fmt.Errorf("snapshot load key %s/%s v%d: %w", scope, meta.StreamID, kv, err)
			}
			aad, err := messaging.BuildAAD(meta.StreamID, meta.StreamType, bcName)
			if err != nil {
				return nil, err
			}
			return env.Decrypt(ctx, key, ciphertext[keyVersionHeaderLen:], aad)
		},
	)
	// Always compress BEFORE encrypting.
	return []snapshot.PayloadTransformer{gz, encTF}, nil
}
