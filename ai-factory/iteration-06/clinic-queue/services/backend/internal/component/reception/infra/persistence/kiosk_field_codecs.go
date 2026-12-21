package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/store"

	v1 "clinicqueue/internal/component/reception/domain/events/v1"
)

type rotatableCiphertext struct {
	Ciphertext string `json:"ciphertext"`
	KeyVersion int    `json:"key_version"`
}

// kioskTokenSecretFieldCodec encrypts KioskTokenIssued.TokenSecret as a
// rotatable operational secret keyed by kiosk_id. Decode fails fast when the
// stored key version is missing rather than redacting the field to "".
func kioskTokenSecretFieldCodec() FieldCodec[FieldDeps, v1.KioskTokenIssued, string] {
	return FieldCodec[FieldDeps, v1.KioskTokenIssued, string]{
		Encode: func(
			ctx context.Context,
			dep FieldDeps,
			_ string,
			_ string,
			ev v1.KioskTokenIssued,
			val string,
		) (json.RawMessage, error) {
			key, err := dep.Keys.GetActiveKey(ctx, dep.DB, KioskTokenScope, ev.KioskID)
			if err != nil {
				return nil, err
			}
			session, err := dep.Sessions.Open(ctx, dep.Env, key)
			if err != nil {
				return nil, err
			}
			ciphertext, err := session.EncryptString(val, nil)
			if err != nil {
				return nil, err
			}
			raw, err := json.Marshal(rotatableCiphertext{
				Ciphertext: ciphertext,
				KeyVersion: key.KeyVersion,
			})
			if err != nil {
				return nil, fmt.Errorf("marshal encrypted kiosk token secret: %w", err)
			}
			return raw, nil
		},
		Decode: func(
			ctx context.Context,
			dep FieldDeps,
			pe store.PersistedEvent,
			raw json.RawMessage,
		) (string, error) {
			var stored rotatableCiphertext
			if err := json.Unmarshal(raw, &stored); err != nil {
				return "", fmt.Errorf("unmarshal encrypted kiosk token secret: %w", err)
			}
			if stored.Ciphertext == "" {
				return "", nil
			}
			key, err := dep.Keys.GetKey(
				ctx,
				dep.DB,
				KioskTokenScope,
				pe.StreamID,
				stored.KeyVersion,
			)
			if err != nil {
				return "", err
			}
			session, err := dep.Sessions.Open(ctx, dep.Env, key)
			if err != nil {
				return "", err
			}
			return session.DecryptString(stored.Ciphertext, nil)
		},
	}
}
