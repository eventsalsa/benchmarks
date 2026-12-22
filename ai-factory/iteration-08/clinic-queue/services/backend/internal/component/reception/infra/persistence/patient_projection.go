package persistence

import (
	"context"
	"strings"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// PatientProjection updates the reception patient directory and blind index inline.
type PatientProjection struct {
	keys   *Keys
	hasher hash.Hasher
}

// NewPatientProjection constructs the patient read-model projection.
func NewPatientProjection(keys *Keys, hasher hash.Hasher) *PatientProjection {
	return &PatientProjection{keys: keys, hasher: hasher}
}

// Handle applies one patient-stream event inside the write transaction.
func (p *PatientProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoder, err := NewEventDecoder(p.keys, tx)
	if err != nil {
		return err
	}
	defer decoder.Close()
	event, err := decoder.Decode(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := event.(type) {
	case v1.PatientRegistered:
		return p.onRegistered(ctx, tx, pe, ev)
	case v1.PatientContactUpdated:
		return p.onContactUpdated(ctx, tx, pe, ev)
	case v1.PatientErased:
		return p.onErased(ctx, tx, pe, ev)
	default:
		return nil
	}
}

func (p *PatientProjection) onRegistered(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.PatientRegistered,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	fullName, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_full_name", ev.FullName)
	if err != nil {
		return err
	}
	contactInfo, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_contact_info", ev.ContactInfo)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO reception.patients (patient_id, full_name_cipher, contact_info_cipher, erased, version, updated_at)
VALUES ($1, $2, $3, FALSE, $4, NOW())
ON CONFLICT (patient_id) DO UPDATE SET
    full_name_cipher = EXCLUDED.full_name_cipher,
    contact_info_cipher = EXCLUDED.contact_info_cipher,
    erased = FALSE,
    version = EXCLUDED.version,
    updated_at = NOW()
WHERE patients.version < EXCLUDED.version`,
		ev.PatientID, fullName, contactInfo, pe.StreamVersion,
	); err != nil {
		return err
	}
	return p.upsertBlindIndex(ctx, tx, ev.PatientID, ev.ContactInfo, pe.StreamVersion)
}

func (p *PatientProjection) onContactUpdated(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.PatientContactUpdated,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	contactInfo, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_contact_info", ev.ContactInfo)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE reception.patients
SET contact_info_cipher = $2, version = $3, updated_at = NOW()
WHERE patient_id = $1 AND version < $3`,
		ev.PatientID, contactInfo, pe.StreamVersion,
	); err != nil {
		return err
	}
	return p.upsertBlindIndex(ctx, tx, ev.PatientID, ev.ContactInfo, pe.StreamVersion)
}

func (p *PatientProjection) onErased(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.PatientErased,
) error {
	if _, err := tx.Exec(ctx, `
UPDATE reception.patients
SET full_name_cipher = '', contact_info_cipher = '', erased = TRUE,
    version = GREATEST(version, $2), updated_at = NOW()
WHERE patient_id = $1`,
		ev.PatientID, pe.StreamVersion,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE reception.patient_blind_index
SET contact_bidx = NULL, version = GREATEST(version, $2), updated_at = NOW()
WHERE patient_id = $1`,
		ev.PatientID, pe.StreamVersion,
	); err != nil {
		return err
	}
	return nil
}

func (p *PatientProjection) upsertBlindIndex(
	ctx context.Context,
	tx pgx.Tx,
	patientID, contactInfo string,
	version int64,
) error {
	bidx := contactBlindIndex(p.hasher, contactInfo)
	_, err := tx.Exec(ctx, `
INSERT INTO reception.patient_blind_index (patient_id, contact_bidx, version, updated_at)
VALUES ($1, $2, $3, NOW())
ON CONFLICT (patient_id) DO UPDATE SET
    contact_bidx = EXCLUDED.contact_bidx,
    version = EXCLUDED.version,
    updated_at = NOW()
WHERE patient_blind_index.version < EXCLUDED.version`,
		patientID, bidx, version,
	)
	return err
}

func contactBlindIndex(hasher hash.Hasher, contactInfo string) *string {
	canonical := strings.ToLower(strings.TrimSpace(contactInfo))
	if canonical == "" {
		return nil
	}
	digest := hasher.Hash(canonical)
	return &digest
}

var _ eventsalsaenc.Projection = (*PatientProjection)(nil)
