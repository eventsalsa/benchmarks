package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// PatientProfiles maintains the inline consultations.patient_profiles read model.
type PatientProfiles struct {
	codec    *persistence.EventCodec
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.Projection = (*PatientProfiles)(nil)

// NewPatientProfiles constructs the patient_profiles inline projection.
func NewPatientProfiles(
	codec *persistence.EventCodec,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
) *PatientProfiles {
	return &PatientProfiles{codec: codec, env: env, keyStore: keyStore}
}

// Handle applies PatientProfileRecorded and PatientDataErased inline within the write transaction.
func (p *PatientProfiles) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches cqrspostgres.Projection
	ev, err := p.codec.DecodeSingle(ctx, tx, pe)
	if err != nil {
		return err
	}
	switch e := ev.(type) {
	case eventsv1.PatientProfileRecorded:
		sessions := concrypto.NewSessionCache(p.env)
		defer sessions.Close()
		deps := concrypto.CodecDeps{DBTX: tx, KeyStore: p.keyStore, Sessions: sessions}

		nameAAD, err := messaging.BuildAAD(e.PatientID, "patient_profiles.full_name", persistence.SchemaName)
		if err != nil {
			return err
		}
		nameCT, err := concrypto.EncryptString(ctx, deps, e.PatientID, e.FullName, nameAAD)
		if err != nil {
			return err
		}
		dobAAD, err := messaging.BuildAAD(e.PatientID, "patient_profiles.date_of_birth", persistence.SchemaName)
		if err != nil {
			return err
		}
		dobCT, err := concrypto.EncryptString(ctx, deps, e.PatientID, e.DateOfBirth, dobAAD)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.patient_profiles (
				patient_id, full_name_ct, date_of_birth_ct, erased, recorded_at, stream_version
			) VALUES ($1, $2, $3, FALSE, $4, $5)
			ON CONFLICT (patient_id) DO UPDATE SET
				full_name_ct = EXCLUDED.full_name_ct,
				date_of_birth_ct = EXCLUDED.date_of_birth_ct,
				erased = FALSE,
				recorded_at = EXCLUDED.recorded_at,
				stream_version = EXCLUDED.stream_version
			WHERE consultations.patient_profiles.erased = FALSE
			  AND consultations.patient_profiles.stream_version < EXCLUDED.stream_version
		`, e.PatientID, nameCT, dobCT, e.RecordedAt.UTC(), pe.StreamVersion)
		if err != nil {
			return fmt.Errorf("upsert patient_profiles: %w", err)
		}
	case eventsv1.PatientDataErased:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.patient_profiles (
				patient_id, full_name_ct, date_of_birth_ct, erased, erased_at, stream_version
			) VALUES ($1, NULL, NULL, TRUE, $2, $3)
			ON CONFLICT (patient_id) DO UPDATE SET
				full_name_ct = NULL,
				date_of_birth_ct = NULL,
				erased = TRUE,
				erased_at = EXCLUDED.erased_at,
				stream_version = EXCLUDED.stream_version
			WHERE consultations.patient_profiles.stream_version < EXCLUDED.stream_version
		`, e.PatientID, e.ErasedAt.UTC(), pe.StreamVersion)
		if err != nil {
			return fmt.Errorf("scrub patient_profiles: %w", err)
		}
	default:
		return nil
	}
	return nil
}
