package persistence

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
)

const maxSnapshotBytes = 16 << 20

type patientSnapshotWire struct {
	ID           string    `json:"id"`
	Exists       bool      `json:"exists"`
	Erased       bool      `json:"erased"`
	RegisteredAt time.Time `json:"registered_at"`
	ErasedAt     time.Time `json:"erased_at"`
	EraseReason  string    `json:"erase_reason,omitempty"`
	PIICipher    []byte    `json:"pii_cipher,omitempty"`
}

type patientPIIPayload struct {
	FullName    string `json:"full_name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	DateOfBirth string `json:"date_of_birth"`
}

// NewPatientSnapshotCodec returns a per-field wire DTO codec that compresses PII before encrypting.
func NewPatientSnapshotCodec(env *envelope.Envelope, keyStore *encpostgres.Store) snapshot.Codec[domain.Patient] {
	return snapshot.FuncCodec(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, state domain.Patient) ([]byte, error) {
			wire := patientSnapshotWire{
				ID:           state.ID,
				Exists:       state.Exists,
				Erased:       state.Erased,
				RegisteredAt: state.RegisteredAt,
				ErasedAt:     state.ErasedAt,
				EraseReason:  state.EraseReason,
			}
			if state.Exists && !state.Erased {
				piiBytes, err := json.Marshal(patientPIIPayload{
					FullName:    state.FullName,
					Email:       state.Email,
					Phone:       state.Phone,
					DateOfBirth: state.DateOfBirth,
				})
				if err != nil {
					return nil, err
				}
				gzBytes, err := gzipCompress(piiBytes)
				if err != nil {
					return nil, err
				}
				key, err := keyStore.GetActiveKey(ctx, tx, reccrypto.ScopePatientPII, meta.StreamID)
				if err != nil {
					return nil, err
				}
				aad, err := messaging.BuildAAD(meta.StreamID, meta.StreamType, SchemaName)
				if err != nil {
					return nil, err
				}
				ct, err := env.Encrypt(ctx, key, gzBytes, aad)
				if err != nil {
					return nil, err
				}
				wire.PIICipher = ct
			}
			return json.Marshal(wire)
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.Patient, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return domain.Patient{}, fmt.Errorf("unsupported patient snapshot schema version: %d", meta.SchemaVersion)
			}
			var wire patientSnapshotWire
			if err := json.Unmarshal(payload, &wire); err != nil {
				return domain.Patient{}, err
			}
			st := domain.Patient{
				ID:           wire.ID,
				Exists:       wire.Exists,
				Erased:       wire.Erased,
				RegisteredAt: wire.RegisteredAt,
				ErasedAt:     wire.ErasedAt,
				EraseReason:  wire.EraseReason,
			}
			if len(wire.PIICipher) == 0 || wire.Erased {
				return st, nil
			}
			key, err := keyStore.GetActiveKey(ctx, tx, reccrypto.ScopePatientPII, meta.StreamID)
			if errors.Is(err, encryption.ErrKeyNotFound) {
				destroyed, dErr := keyStore.IsDestroyed(ctx, tx, reccrypto.ScopePatientPII, meta.StreamID)
				if dErr != nil {
					return domain.Patient{}, fmt.Errorf("check key tombstone for patient snapshot: %w", dErr)
				}
				if destroyed {
					return st, nil
				}
				return domain.Patient{}, fmt.Errorf("missing active key for non-erased patient snapshot: %w", err)
			}
			if err != nil {
				return domain.Patient{}, err
			}
			aad, err := messaging.BuildAAD(meta.StreamID, meta.StreamType, SchemaName)
			if err != nil {
				return domain.Patient{}, err
			}
			gzBytes, err := env.Decrypt(ctx, key, wire.PIICipher, aad)
			if err != nil {
				return domain.Patient{}, err
			}
			piiBytes, err := gzipDecompress(gzBytes)
			if err != nil {
				return domain.Patient{}, err
			}
			var pii patientPIIPayload
			if err := json.Unmarshal(piiBytes, &pii); err != nil {
				return domain.Patient{}, err
			}
			st.FullName = pii.FullName
			st.Email = pii.Email
			st.Phone = pii.Phone
			st.DateOfBirth = pii.DateOfBirth
			return st, nil
		},
	)
}

func gzipCompress(plaintext []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(plaintext); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gzipDecompress(data []byte) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func() { _ = gr.Close() }()
	limited := io.LimitReader(gr, maxSnapshotBytes+1)
	out, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(out) > maxSnapshotBytes {
		return nil, fmt.Errorf("snapshot payload exceeds %d bytes", maxSnapshotBytes)
	}
	return out, nil
}
