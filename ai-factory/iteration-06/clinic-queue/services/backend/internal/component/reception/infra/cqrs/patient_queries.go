package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/queries"
)

// PatientQueries serves reception patient read queries from reception.patients.
type PatientQueries struct {
	db    cqrspostgres.TxBeginner
	keys  *encryptionpostgres.Store
	env   *envelope.Envelope
	blind *persistence.BlindIndexer
}

// NewPatientQueries constructs the reception patient query handlers.
func NewPatientQueries(
	db cqrspostgres.TxBeginner,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	blind *persistence.BlindIndexer,
) *PatientQueries {
	if db == nil || keys == nil || env == nil || blind == nil {
		panic("reception cqrs: db, keys, envelope, and blind indexer are required")
	}
	return &PatientQueries{db: db, keys: keys, env: env, blind: blind}
}

// GetPatientByID returns a patient by opaque identifier.
func (h *PatientQueries) GetPatientByID(
	ctx context.Context,
	q *queries.GetPatientByID,
) (*queries.GetPatientByIDResponse, error) {
	patientID, ok := canonicalUUID(q.GetPatientId())
	if !ok {
		return nil, public.ErrPatientNotFound
	}
	patient, err := h.fetchOne(ctx, `WHERE patient_id = $1::uuid`, patientID)
	if err != nil {
		return nil, err
	}
	return &queries.GetPatientByIDResponse{Patient: patient}, nil
}

// FindPatientByEmail returns a patient by canonicalized email blind index.
func (h *PatientQueries) FindPatientByEmail(
	ctx context.Context,
	q *queries.FindPatientByEmail,
) (*queries.FindPatientByEmailResponse, error) {
	idx := h.blind.EmailIndex(q.GetEmail())
	if idx == nil {
		return nil, public.ErrPatientNotFound
	}
	patient, err := h.fetchOne(ctx, `WHERE email_bidx = $1`, idx)
	if err != nil {
		return nil, err
	}
	return &queries.FindPatientByEmailResponse{Patient: patient}, nil
}

// FindPatientByPhone returns a patient by canonicalized phone blind index.
func (h *PatientQueries) FindPatientByPhone(
	ctx context.Context,
	q *queries.FindPatientByPhone,
) (*queries.FindPatientByPhoneResponse, error) {
	idx := h.blind.PhoneIndex(q.GetPhone())
	if idx == nil {
		return nil, public.ErrPatientNotFound
	}
	patient, err := h.fetchOne(ctx, `WHERE phone_bidx = $1`, idx)
	if err != nil {
		return nil, err
	}
	return &queries.FindPatientByPhoneResponse{Patient: patient}, nil
}

func (h *PatientQueries) fetchOne(
	ctx context.Context,
	whereClause string,
	arg any,
) (*queries.Patient, error) {
	var result *queries.Patient
	err := cqrspostgres.InReadTx(ctx, h.db, func(ctx context.Context, tx pgx.Tx) error {
		sessions := persistence.NewSessionCache()
		defer sessions.Close()

		row := tx.QueryRow(ctx, `
			SELECT patient_id::text,
				COALESCE(full_name_enc, ''::bytea),
				COALESCE(email_enc, ''::bytea),
				COALESCE(phone_enc, ''::bytea),
				version, registered_at, erased_at
			FROM reception.patients
			`+whereClause, arg)

		var patientID string
		var fullNameEnc, emailEnc, phoneEnc []byte
		var version int64
		var registeredAtScan, erasedAtScan pgTimestamp
		if err := row.Scan(
			&patientID,
			&fullNameEnc,
			&emailEnc,
			&phoneEnc,
			&version,
			&registeredAtScan,
			&erasedAtScan,
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrPatientNotFound
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return public.ErrPatientNotFound
			}
			return err
		}

		erased := erasedAtScan.Valid
		var fullName, email, phone string
		if !erased {
			var keyMissingFullName, keyMissingEmail, keyMissingPhone bool
			var decryptErr error
			fullName, keyMissingFullName, decryptErr = decryptPatientField(
				ctx, tx, h.keys, h.env, sessions, patientID, fullNameEnc,
			)
			if decryptErr != nil {
				return decryptErr
			}
			email, keyMissingEmail, decryptErr = decryptPatientField(
				ctx, tx, h.keys, h.env, sessions, patientID, emailEnc,
			)
			if decryptErr != nil {
				return decryptErr
			}
			phone, keyMissingPhone, decryptErr = decryptPatientField(
				ctx, tx, h.keys, h.env, sessions, patientID, phoneEnc,
			)
			if decryptErr != nil {
				return decryptErr
			}
			if keyMissingFullName || keyMissingEmail || keyMissingPhone {
				erased = true
				fullName, email, phone = "", "", ""
			}
		}

		patient := &queries.Patient{
			PatientId:    patientID,
			FullName:     fullName,
			Email:        email,
			Phone:        phone,
			RegisteredAt: timestampOrNil(registeredAtScan.Time),
			Version:      version,
			Erased:       erased,
		}
		if erasedAtScan.Valid {
			patient.ErasedAt = timestampOrNil(erasedAtScan.Time)
		}
		result = patient
		return nil
	})
	if err != nil {
		return nil, MapError(err)
	}
	return result, nil
}

func decryptPatientField(
	ctx context.Context,
	tx pgx.Tx,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
	sessions *persistence.SessionCache,
	patientID string,
	ciphertext []byte,
) (string, bool, error) {
	if len(ciphertext) == 0 {
		return "", false, nil
	}
	plaintext, err := persistence.DecryptStringWithActiveKey(
		ctx, tx, keys, env, sessions, persistence.PatientScope, patientID, string(ciphertext),
	)
	if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
		return "", true, nil
	}
	if err != nil {
		return "", false, err
	}
	return plaintext, false, nil
}
