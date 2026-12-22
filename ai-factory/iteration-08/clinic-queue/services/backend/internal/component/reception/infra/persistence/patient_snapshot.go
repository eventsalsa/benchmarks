package persistence

import (
	"context"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
)

// NewPatientSnapshotTransformer encrypts single-subject patient snapshots after gzip compression.
func NewPatientSnapshotTransformer(keys *Keys) snapshot.PayloadTransformer {
	return snapshot.FuncTransformer(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			key, err := keys.Store.GetActiveKey(ctx, tx, PatientKeyScope, meta.StreamID)
			if err != nil {
				return nil, err
			}
			sessions := NewSessionCache(keys.Envelope)
			defer sessions.Close()
			session, err := sessions.Get(ctx, key)
			if err != nil {
				return nil, err
			}
			return session.Encrypt(payload, fieldAAD(PatientKeyScope, meta.StreamID, "snapshot"))
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) ([]byte, error) {
			key, err := keys.Store.GetActiveKey(ctx, tx, PatientKeyScope, meta.StreamID)
			if err != nil {
				return nil, err
			}
			sessions := NewSessionCache(keys.Envelope)
			defer sessions.Close()
			session, err := sessions.Get(ctx, key)
			if err != nil {
				return nil, err
			}
			return session.Decrypt(payload, fieldAAD(PatientKeyScope, meta.StreamID, "snapshot"))
		},
	)
}

func newPatientSnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.PatientState], error) {
	return snapshot.NewRepository[domain.PatientState](
		reader,
		snapshotStore,
		snapshot.RepositoryConfig[domain.PatientState]{
			StreamType:  "patient",
			Codec:       snapshot.JSON[domain.PatientState](),
			Initializer: domain.InitialPatient,
			ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.PatientState, events []store.PersistedEvent) (domain.PatientState, error) {
				decoder, err := NewEventDecoder(keys, tx)
				if err != nil {
					return state, err
				}
				defer decoder.Close()
				for _, pe := range events {
					event, err := decoder.Decode(ctx, pe)
					if err != nil {
						return state, err
					}
					state = domain.EvolvePatient(state, event)
				}
				return state, nil
			},
			Transformers:           []snapshot.PayloadTransformer{snapshot.Gzip(), NewPatientSnapshotTransformer(keys)},
			SchemaVersion:          1,
			SkipStreamVerification: true,
		},
	)
}
