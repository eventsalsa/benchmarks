package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"
)

const SnapshotEvery = 5

type encryptedSnapshot struct {
	Scope      string `json:"scope"`
	ScopeID    string `json:"sid"`
	KeyVersion int    `json:"kv"`
	Ciphertext []byte `json:"ct"`
}

// SaveSnapshot stores an envelope-encrypted snapshot when streamVersion > 0 and streamVersion % SnapshotEvery == 0.
func SaveSnapshot[S any](ctx context.Context, crypto *CryptoDeps, ss snapshot.Store, tx pgx.Tx, streamType, streamID, scope, scopeID string, streamVersion int64, state S) error {
	if ss == nil || streamVersion <= 0 || streamVersion%SnapshotEvery != 0 {
		return nil
	}
	plaintext, err := json.Marshal(state)
	if err != nil {
		return err
	}
	sc := crypto.NewSessionCache(tx)
	defer sc.Close()
	ct, kv, err := sc.EncryptBytes(ctx, scope, scopeID, "snapshot:"+streamType+":"+streamID, plaintext)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(encryptedSnapshot{
		Scope:      scope,
		ScopeID:    scopeID,
		KeyVersion: kv,
		Ciphertext: ct,
	})
	if err != nil {
		return err
	}
	return ss.Put(ctx, tx, &snapshot.Snapshot{
		StreamType:    streamType,
		StreamID:      streamID,
		StreamVersion: streamVersion,
		SchemaVersion: 1,
		Payload:       payload,
		CreatedAt:     time.Now().UTC(),
	})
}

// LoadSnapshot loads and decrypts the latest snapshot if present.
func LoadSnapshot[S any](ctx context.Context, crypto *CryptoDeps, ss snapshot.Store, tx pgx.Tx, streamType, streamID, scope, scopeID string, erasable bool) (S, int64, bool, error) {
	var zero S
	if ss == nil {
		return zero, 0, false, nil
	}
	snap, err := ss.Get(ctx, tx, streamType, streamID, 1)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, 0, false, nil
		}
		return zero, 0, false, err
	}
	if len(snap.Payload) == 0 {
		return zero, 0, false, nil
	}
	var env encryptedSnapshot
	if err := json.Unmarshal(snap.Payload, &env); err != nil {
		return zero, 0, false, err
	}
	sc := crypto.NewSessionCache(tx)
	defer sc.Close()
	aad := "snapshot:" + streamType + ":" + streamID
	var pt []byte
	if erasable {
		pt, err = sc.DecryptErasableBytes(ctx, scope, scopeID, aad, env.Ciphertext)
	} else {
		pt, err = sc.DecryptRotatableBytes(ctx, scope, scopeID, aad, env.KeyVersion, env.Ciphertext)
	}
	if err != nil || len(pt) == 0 {
		return zero, 0, false, err
	}
	var state S
	if err := json.Unmarshal(pt, &state); err != nil {
		return zero, 0, false, err
	}
	return state, snap.StreamVersion, true, nil
}
