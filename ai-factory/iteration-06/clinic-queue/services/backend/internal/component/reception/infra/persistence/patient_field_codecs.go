package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/store"

	v1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// patientTextFieldCodec encrypts one erasable patient text field under the
// patient's active subject DEK. Encode never creates keys; Decode redacts
// missing or destroyed keys to the empty string.
func patientTextFieldCodec(
	fieldName string,
) FieldCodec[FieldDeps, v1.PatientRegistered, string] {
	return FieldCodec[FieldDeps, v1.PatientRegistered, string]{
		Encode: func(
			ctx context.Context,
			dep FieldDeps,
			_ string,
			_ string,
			ev v1.PatientRegistered,
			val string,
		) (json.RawMessage, error) {
			ciphertext, _, err := EncryptStringWithActiveKey(
				ctx,
				dep.DB,
				dep.Keys,
				dep.Env,
				dep.Sessions,
				PatientScope,
				ev.PatientID,
				val,
			)
			if err != nil {
				return nil, err
			}
			raw, err := json.Marshal(ciphertext)
			if err != nil {
				return nil, fmt.Errorf("marshal encrypted %s: %w", fieldName, err)
			}
			return raw, nil
		},
		Decode: func(
			ctx context.Context,
			dep FieldDeps,
			pe store.PersistedEvent,
			raw json.RawMessage,
		) (string, error) {
			var ciphertext string
			if err := json.Unmarshal(raw, &ciphertext); err != nil {
				return "", fmt.Errorf("unmarshal encrypted %s: %w", fieldName, err)
			}
			if ciphertext == "" {
				return "", nil
			}
			plaintext, err := DecryptStringWithActiveKey(
				ctx,
				dep.DB,
				dep.Keys,
				dep.Env,
				dep.Sessions,
				PatientScope,
				pe.StreamID,
				ciphertext,
			)
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return "", nil
			}
			if err != nil {
				return "", err
			}
			return plaintext, nil
		},
	}
}
