package projections

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

type PatientDirectory struct {
	codec         cqrspostgres.EventCodec[v1.Event]
	keyStore      *encryptionpostgres.Store
	hasher        hash.Hasher
	snapshotStore snapshot.Store
	streamType    string
}

var _ cqrspostgres.Projection = (*PatientDirectory)(nil)

func NewPatientDirectory(
	codec cqrspostgres.EventCodec[v1.Event],
	keyStore *encryptionpostgres.Store,
	hasher hash.Hasher,
	snapshotStore snapshot.Store,
	streamType string,
) *PatientDirectory {
	return &PatientDirectory{
		codec:         codec,
		keyStore:      keyStore,
		hasher:        hasher,
		snapshotStore: snapshotStore,
		streamType:    streamType,
	}
}

func (p *PatientDirectory) Name() string { return "patient_directory" }

func (p *PatientDirectory) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "PatientRegistered":
		return p.handleRegistered(ctx, tx, event)
	case "PatientContactUpdated":
		return p.handleContactUpdated(ctx, tx, event)
	case "PatientErased":
		return p.handleErased(ctx, tx, event)
	default:
		return nil
	}
}

func (p *PatientDirectory) handleRegistered(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{event})
	if err != nil || len(decoded) == 0 {
		return err
	}
	registered, ok := decoded[0].(v1.PatientRegistered)
	if !ok {
		return nil
	}
	bidx := p.blindIndex(registered.ContactPhone)
	_, err = tx.Exec(ctx, `
		INSERT INTO reception.patient_directory (
			patient_id, full_name, contact_phone, phone_bidx, erased, registered_at, updated_at, stream_version
		) VALUES ($1, $2, $3, $4, FALSE, $5, $5, $6)
		ON CONFLICT (patient_id) DO UPDATE SET
			full_name = EXCLUDED.full_name,
			contact_phone = EXCLUDED.contact_phone,
			phone_bidx = EXCLUDED.phone_bidx,
			erased = EXCLUDED.erased,
			registered_at = EXCLUDED.registered_at,
			updated_at = EXCLUDED.updated_at,
			stream_version = EXCLUDED.stream_version
		WHERE EXCLUDED.stream_version > reception.patient_directory.stream_version`,
		registered.PatientID,
		registered.FullName,
		registered.ContactPhone,
		bidx,
		registered.RegisteredAt,
		event.StreamVersion,
	)
	return mapPatientDirectoryError(err)
}

func (p *PatientDirectory) handleContactUpdated(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{event})
	if err != nil || len(decoded) == 0 {
		return err
	}
	updated, ok := decoded[0].(v1.PatientContactUpdated)
	if !ok {
		return nil
	}
	bidx := p.blindIndex(updated.ContactPhone)
	_, err = tx.Exec(ctx, `
		UPDATE reception.patient_directory
		SET contact_phone = $2,
			phone_bidx = $3,
			updated_at = $4,
			stream_version = $5
		WHERE patient_id = $1 AND stream_version < $5`,
		updated.PatientID,
		updated.ContactPhone,
		bidx,
		updated.UpdatedAt,
		event.StreamVersion,
	)
	return mapPatientDirectoryError(err)
}

func (p *PatientDirectory) handleErased(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{event})
	if err != nil || len(decoded) == 0 {
		return err
	}
	erased, ok := decoded[0].(v1.PatientErased)
	if !ok {
		return nil
	}
	if err := p.keyStore.DestroyKeys(ctx, tx, "patient", erased.PatientID); err != nil {
		return err
	}
	if err := p.snapshotStore.Delete(ctx, tx, p.streamType, erased.PatientID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE reception.patient_directory
		SET full_name = '',
			contact_phone = '',
			phone_bidx = NULL,
			erased = TRUE,
			erased_at = $2,
			updated_at = $2,
			stream_version = $3
		WHERE patient_id = $1 AND stream_version < $3`,
		erased.PatientID,
		erased.ErasedAt,
		event.StreamVersion,
	)
	return err
}

func (p *PatientDirectory) blindIndex(phone string) any {
	canonical := strings.ToLower(strings.TrimSpace(phone))
	if canonical == "" {
		return nil
	}
	return p.hasher.Hash(canonical)
}

func mapPatientDirectoryError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		(strings.Contains(pgErr.ConstraintName, "phone_bidx") || strings.Contains(pgErr.Message, "phone_bidx")) {
		return domain.ErrPhoneAlreadyInUse
	}
	return err
}
