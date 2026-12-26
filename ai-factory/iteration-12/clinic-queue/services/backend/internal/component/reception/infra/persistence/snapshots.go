package persistence

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"
)

func snapshotAAD(meta snapshot.PayloadMeta) []byte {
	return []byte("reception:snapshot:" + meta.StreamType + ":" + meta.StreamID)
}

// PatientSnapshotTransformers returns [Gzip, encryptTransformer] so plaintext is compressed
// before envelope encryption under the patient's erasable DEK.
func PatientSnapshotTransformers(keyStore *encryptionpg.Store, env *envelope.Envelope) ([]snapshot.PayloadTransformer, error) {
	gz, err := snapshot.Gzip()
	if err != nil {
		return nil, fmt.Errorf("create gzip transformer: %w", err)
	}
	enc := snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			key, err := keyStore.GetActiveKey(ctx, tx, PatientPIIScope, meta.StreamID)
			if err != nil {
				return nil, fmt.Errorf("snapshot encrypt get key: %w", err)
			}
			sess, err := env.OpenSession(ctx, key)
			if err != nil {
				return nil, fmt.Errorf("snapshot encrypt open session: %w", err)
			}
			defer sess.Close()
			return sess.Encrypt(payload, snapshotAAD(meta))
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			key, err := keyStore.GetActiveKey(ctx, tx, PatientPIIScope, meta.StreamID)
			if err != nil {
				if errors.Is(err, encryption.ErrKeyNotFound) {
					return nil, fmt.Errorf("patient snapshot key destroyed: %w", err)
				}
				return nil, fmt.Errorf("snapshot decrypt get key: %w", err)
			}
			sess, err := env.OpenSession(ctx, key)
			if err != nil {
				return nil, fmt.Errorf("snapshot decrypt open session: %w", err)
			}
			defer sess.Close()
			return sess.Decrypt(payload, snapshotAAD(meta))
		},
	)
	return []snapshot.PayloadTransformer{gz, enc}, nil
}
