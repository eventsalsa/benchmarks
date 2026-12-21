package persistence

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"clinicqueue/internal/component/reception/domain"
)

// PatientStreamType is the event store stream partition for Patient aggregates.
const PatientStreamType = "Patient"

// ClinicQueueStreamType is the event store stream partition for ClinicQueue aggregates.
const ClinicQueueStreamType = "ClinicQueue"

func newPatientSnapshotConfig(
	codec *EventCodec,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) snapshot.RepositoryConfig[domain.Patient] {
	return snapshot.RepositoryConfig[domain.Patient]{
		Codec:       snapshot.JSON[domain.Patient](),
		Initializer: domain.InitialPatient,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.Patient, events []store.PersistedEvent) (domain.Patient, error) {
			decoded, err := codec.Decode(ctx, tx, events)
			if err != nil {
				return state, err
			}
			for i := range decoded {
				state = domain.EvolvePatient(state, decoded[i])
			}
			return state, nil
		},
		StreamType:             PatientStreamType,
		SchemaVersion:          1,
		SkipStreamVerification: true,
		Transformers: []snapshot.PayloadTransformer{
			snapshot.Gzip(),
			patientSnapshotTransformer(keys, env),
		},
	}
}

func patientSnapshotTransformer(
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) snapshot.PayloadTransformer {
	compressor := snapshot.Gzip()
	return snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			sessions := NewSessionCache()
			defer sessions.Close()
			ciphertext, _, err := EncryptBytesWithActiveKey(
				ctx,
				tx,
				keys,
				env,
				sessions,
				PatientScope,
				meta.StreamID,
				payload,
			)
			return ciphertext, err
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			sessions := NewSessionCache()
			defer sessions.Close()
			plaintext, err := DecryptBytesWithActiveKey(
				ctx,
				tx,
				keys,
				env,
				sessions,
				PatientScope,
				meta.StreamID,
				payload,
			)
			if err != nil {
				if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
					return redactedPatientSnapshot(ctx, tx, meta, compressor)
				}
				return nil, err
			}
			return plaintext, nil
		},
	)
}

func redactedPatientSnapshot(
	ctx context.Context,
	tx pgx.Tx,
	meta snapshot.PayloadMeta,
	compressor snapshot.PayloadTransformer,
) ([]byte, error) {
	raw, err := json.Marshal(domain.Patient{
		PatientID:  meta.StreamID,
		Registered: true,
	})
	if err != nil {
		return nil, err
	}
	return compressor.Transform(ctx, tx, meta, raw)
}

func newClinicQueueSnapshotConfig(codec *EventCodec) snapshot.RepositoryConfig[domain.ClinicQueue] {
	return snapshot.RepositoryConfig[domain.ClinicQueue]{
		Codec:       snapshot.JSON[domain.ClinicQueue](),
		Initializer: domain.InitialClinicQueue,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.ClinicQueue, events []store.PersistedEvent) (domain.ClinicQueue, error) {
			decoded, err := codec.Decode(ctx, tx, events)
			if err != nil {
				return state, err
			}
			for i := range decoded {
				state = domain.EvolveClinicQueue(state, decoded[i])
			}
			return state, nil
		},
		StreamType:             ClinicQueueStreamType,
		SchemaVersion:          1,
		SkipStreamVerification: true,
		Transformers:           []snapshot.PayloadTransformer{snapshot.Gzip()},
	}
}
