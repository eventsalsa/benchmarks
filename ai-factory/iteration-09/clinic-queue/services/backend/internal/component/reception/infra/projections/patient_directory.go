package projections

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

type PatientDirectoryProjection struct {
	codec  *recpersistence.EventCodec
	hasher *hash.HMACHasher
}

func NewPatientDirectoryProjection(codec *recpersistence.EventCodec, hasher *hash.HMACHasher) *PatientDirectoryProjection {
	return &PatientDirectoryProjection{codec: codec, hasher: hasher}
}

func (p *PatientDirectoryProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return err
	}
	switch ev := decoded.(type) {
	case eventsv1.PatientRegistered:
		email := strings.ToLower(strings.TrimSpace(ev.Email))
		var bidx []byte
		if email != "" {
			bidx = []byte(p.hasher.Hash(email))
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.patient_directory (patient_id, status, email_bidx, version)
			VALUES ($1, 'active', $2, $3)
			ON CONFLICT (patient_id) DO UPDATE
			SET status = 'active', email_bidx = EXCLUDED.email_bidx, version = EXCLUDED.version
			WHERE reception.patient_directory.version < EXCLUDED.version`,
			ev.PatientID, bidx, pe.StreamVersion)
		return err
	case eventsv1.PatientErased:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.patient_directory (patient_id, status, email_bidx, version)
			VALUES ($1, 'erased', NULL, $2)
			ON CONFLICT (patient_id) DO UPDATE
			SET status = 'erased', email_bidx = NULL, version = EXCLUDED.version
			WHERE reception.patient_directory.version < EXCLUDED.version`,
			ev.PatientID, pe.StreamVersion)
		return err
	default:
		return nil
	}
}

var _ postgres.Projection = (*PatientDirectoryProjection)(nil)
