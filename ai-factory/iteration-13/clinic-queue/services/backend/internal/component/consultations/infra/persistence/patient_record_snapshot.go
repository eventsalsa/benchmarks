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

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
)

const maxSnapshotBytes = 16 << 20

type patientRecordSnapshotWire struct {
	ID         string    `json:"id"`
	Exists     bool      `json:"exists"`
	Erased     bool      `json:"erased"`
	RecordedAt time.Time `json:"recorded_at"`
	ErasedAt   time.Time `json:"erased_at"`
	PIICipher  []byte    `json:"pii_cipher,omitempty"`
}

type patientRecordPII struct {
	FullName    string `json:"full_name"`
	DateOfBirth string `json:"date_of_birth"`
}

// NewPatientRecordSnapshotCodec returns a per-field wire DTO codec that compresses PII before encrypting.
func NewPatientRecordSnapshotCodec(env *envelope.Envelope, keyStore *encpostgres.Store) snapshot.Codec[domain.PatientRecord] {
	return snapshot.FuncCodec(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, state domain.PatientRecord) ([]byte, error) {
			wire := patientRecordSnapshotWire{
				ID:         state.ID,
				Exists:     state.Exists,
				Erased:     state.Erased,
				RecordedAt: state.RecordedAt,
				ErasedAt:   state.ErasedAt,
			}
			if state.Exists && !state.Erased {
				piiBytes, err := json.Marshal(patientRecordPII{
					FullName:    state.FullName,
					DateOfBirth: state.DateOfBirth,
				})
				if err != nil {
					return nil, err
				}
				gzBytes, err := gzipCompress(piiBytes)
				if err != nil {
					return nil, err
				}
				key, err := keyStore.GetActiveKey(ctx, tx, concrypto.ScopePatientData, meta.StreamID)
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
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.PatientRecord, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return domain.PatientRecord{}, fmt.Errorf("unsupported patient_record snapshot schema version: %d", meta.SchemaVersion)
			}
			var wire patientRecordSnapshotWire
			if err := json.Unmarshal(payload, &wire); err != nil {
				return domain.PatientRecord{}, err
			}
			st := domain.PatientRecord{
				ID:         wire.ID,
				Exists:     wire.Exists,
				Erased:     wire.Erased,
				RecordedAt: wire.RecordedAt,
				ErasedAt:   wire.ErasedAt,
			}
			if len(wire.PIICipher) == 0 || wire.Erased {
				return st, nil
			}
			key, err := keyStore.GetActiveKey(ctx, tx, concrypto.ScopePatientData, meta.StreamID)
			if errors.Is(err, encryption.ErrKeyNotFound) {
				destroyed, dErr := keyStore.IsDestroyed(ctx, tx, concrypto.ScopePatientData, meta.StreamID)
				if dErr != nil {
					return domain.PatientRecord{}, fmt.Errorf("check key tombstone for patient_record snapshot: %w", dErr)
				}
				if destroyed {
					return st, nil
				}
				return domain.PatientRecord{}, fmt.Errorf("missing active key for non-erased patient_record snapshot: %w", err)
			}
			if err != nil {
				return domain.PatientRecord{}, err
			}
			aad, err := messaging.BuildAAD(meta.StreamID, meta.StreamType, SchemaName)
			if err != nil {
				return domain.PatientRecord{}, err
			}
			gzBytes, err := env.Decrypt(ctx, key, wire.PIICipher, aad)
			if err != nil {
				return domain.PatientRecord{}, err
			}
			piiBytes, err := gzipDecompress(gzBytes)
			if err != nil {
				return domain.PatientRecord{}, err
			}
			var pii patientRecordPII
			if err := json.Unmarshal(piiBytes, &pii); err != nil {
				return domain.PatientRecord{}, err
			}
			st.FullName = pii.FullName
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
