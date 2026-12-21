package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/store"

	v1 "clinicqueue/internal/component/consultation/domain/events/v1"
)

// notesFieldCodec encrypts ClinicalNotesRecorded.Notes under the patient's
// existing subject DEK. It never creates keys and maps missing destroyed keys
// to ErrKeyDestroyed while redacting missing keys on decode to "".
func notesFieldCodec() FieldCodec[FieldDeps, v1.ClinicalNotesRecorded, string] {
	return FieldCodec[FieldDeps, v1.ClinicalNotesRecorded, string]{
		Encode: func(
			ctx context.Context,
			dep FieldDeps,
			_ string,
			_ string,
			ev v1.ClinicalNotesRecorded,
			val string,
		) (json.RawMessage, error) {
			key, err := dep.Keys.GetActiveKey(ctx, dep.DB, PatientScope, ev.PatientID)
			if errors.Is(err, encryption.ErrKeyNotFound) {
				destroyed, checkErr := IsKeyDestroyed(ctx, dep.DB, PatientScope, ev.PatientID)
				if checkErr != nil {
					return nil, checkErr
				}
				if destroyed {
					return nil, encryption.ErrKeyDestroyed
				}
				return nil, err
			}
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
			raw, err := json.Marshal(ciphertext)
			if err != nil {
				return nil, fmt.Errorf("marshal encrypted notes: %w", err)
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
				return "", fmt.Errorf("unmarshal encrypted notes: %w", err)
			}
			if ciphertext == "" {
				return "", nil
			}
			var routing struct {
				PatientID string `json:"patient_id"`
			}
			if err := json.Unmarshal(pe.Payload, &routing); err != nil {
				return "", fmt.Errorf("decode ClinicalNotesRecorded routing fields: %w", err)
			}
			plaintext, err := DecryptStringWithActiveKey(
				ctx,
				dep.DB,
				dep.Keys,
				dep.Env,
				dep.Sessions,
				PatientScope,
				routing.PatientID,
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
