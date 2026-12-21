// Package projections implements reception's inline read-model projections.
package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
	"clinicqueue/internal/component/reception/infra/persistence"
)

// PatientDirectoryProjection maintains reception.patients synchronously inside
// the RegisterPatient and ErasePatient write transactions.
type PatientDirectoryProjection struct {
	codec     *persistence.EventCodec
	blind     *persistence.BlindIndexer
	keys      *encryptionpostgres.Store
	env       *envelope.Envelope
	snapshots snapshot.Store
}

// NewPatientDirectoryProjection constructs the patient_directory projection.
func NewPatientDirectoryProjection(
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	blind *persistence.BlindIndexer,
	snapshots snapshot.Store,
) *PatientDirectoryProjection {
	if keys == nil || env == nil || blind == nil || snapshots == nil {
		panic("reception projections: keys, envelope, blind indexer, and snapshots are required")
	}
	codec, err := persistence.NewEventCodec(persistence.CodecDeps{Keys: keys, Env: env})
	if err != nil {
		panic(fmt.Sprintf("reception projections: event codec: %v", err))
	}
	return &PatientDirectoryProjection{
		codec:     codec,
		blind:     blind,
		keys:      keys,
		env:       env,
		snapshots: snapshots,
	}
}

// Name returns the read-model name used by tracing decorators.
func (p *PatientDirectoryProjection) Name() string { return "patient_directory" }

// Handle applies PatientRegistered and PatientErased to reception.patients idempotently.
func (p *PatientDirectoryProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "PatientRegistered":
		return p.handleRegistered(ctx, tx, pe)
	case "PatientErased":
		return p.handleErased(ctx, tx, pe)
	default:
		return nil
	}
}

func (p *PatientDirectoryProjection) handleRegistered(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return err
	}
	ev, ok := decoded.(eventsv1.PatientRegistered)
	if !ok {
		return fmt.Errorf("reception projections: unexpected event type %T", decoded)
	}

	sessions := persistence.NewSessionCache()
	defer sessions.Close()

	fullNameEnc, _, err := persistence.EncryptStringWithActiveKey(
		ctx, tx, p.keys, p.env, sessions, persistence.PatientScope, ev.PatientID, ev.FullName,
	)
	if err != nil {
		return err
	}
	emailEnc, _, err := persistence.EncryptStringWithActiveKey(
		ctx, tx, p.keys, p.env, sessions, persistence.PatientScope, ev.PatientID, ev.Email,
	)
	if err != nil {
		return err
	}
	phoneEnc, _, err := persistence.EncryptStringWithActiveKey(
		ctx, tx, p.keys, p.env, sessions, persistence.PatientScope, ev.PatientID, ev.Phone,
	)
	if err != nil {
		return err
	}

	emailIdx := p.blind.EmailIndex(ev.Email)
	phoneIdx := p.blind.PhoneIndex(ev.Phone)

	_, err = tx.Exec(ctx, `
		INSERT INTO reception.patients (
			patient_id, full_name_enc, email_enc, phone_enc,
			email_bidx, phone_bidx, version, registered_at
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (patient_id) DO UPDATE SET
			full_name_enc = EXCLUDED.full_name_enc,
			email_enc = EXCLUDED.email_enc,
			phone_enc = EXCLUDED.phone_enc,
			email_bidx = EXCLUDED.email_bidx,
			phone_bidx = EXCLUDED.phone_bidx,
			version = EXCLUDED.version,
			registered_at = EXCLUDED.registered_at
		WHERE reception.patients.version < EXCLUDED.version
	`,
		ev.PatientID,
		[]byte(fullNameEnc),
		[]byte(emailEnc),
		[]byte(phoneEnc),
		nullableBytes(emailIdx),
		nullableBytes(phoneIdx),
		pe.StreamVersion,
		ev.RegisteredAt,
	)
	return err
}

func (p *PatientDirectoryProjection) handleErased(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return err
	}
	ev, ok := decoded.(eventsv1.PatientErased)
	if !ok {
		return fmt.Errorf("reception projections: unexpected event type %T", decoded)
	}
	if err := p.keys.DestroyKeys(ctx, tx, persistence.PatientScope, ev.PatientID); err != nil {
		return err
	}
	if err := p.snapshots.Delete(ctx, tx, persistence.PatientStreamType, ev.PatientID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE reception.patients
		SET full_name_enc = NULL,
			email_enc = NULL,
			phone_enc = NULL,
			email_bidx = NULL,
			phone_bidx = NULL,
			erased_at = $2,
			version = $3
		WHERE patient_id = $1::uuid
			AND version < $3
	`,
		ev.PatientID,
		ev.ErasedAt,
		pe.StreamVersion,
	)
	return err
}

func nullableBytes(b []byte) any {
	if b == nil {
		return nil
	}
	return b
}
