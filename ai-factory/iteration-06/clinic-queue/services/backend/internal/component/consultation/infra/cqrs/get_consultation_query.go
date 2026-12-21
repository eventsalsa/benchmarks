package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"clinicqueue/internal/component/consultation/infra/persistence"
	"clinicqueue/internal/component/consultation/public"
	"clinicqueue/internal/component/consultation/public/queries"
)

// GetConsultationHandler serves consultation reads from consultation.consultations.
type GetConsultationHandler struct {
	db   cqrspostgres.TxBeginner
	keys *encryptionpostgres.Store
	env  *envelope.Envelope
}

// NewGetConsultationHandler constructs the GetConsultation query handler.
func NewGetConsultationHandler(
	db cqrspostgres.TxBeginner,
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) *GetConsultationHandler {
	if db == nil || keys == nil || env == nil {
		panic("consultation cqrs: db, keys, and envelope are required")
	}
	return &GetConsultationHandler{db: db, keys: keys, env: env}
}

// Handle returns the consultation summary with decrypted or redacted notes.
func (h *GetConsultationHandler) Handle(
	ctx context.Context,
	q *queries.GetConsultation,
) (*queries.GetConsultationResponse, error) {
	canonicalID, ok := canonicalUUID(q.GetConsultationId())
	if !ok {
		return nil, public.ErrConsultationNotFound
	}
	var result *queries.Consultation
	err := cqrspostgres.InReadTx(ctx, h.db, func(ctx context.Context, tx pgx.Tx) error {
		sessions := persistence.NewSessionCache()
		defer sessions.Close()

		var (
			consultationID  string
			visitID         string
			patientID       string
			clinicID        string
			room            string
			status          string
			notesEnc        []byte
			notesKeyVersion int
			version         int64
			openedAt        pgtype.Timestamptz
			notesRecordedAt pgtype.Timestamptz
		)
		err := tx.QueryRow(ctx, `
			SELECT consultation_id::text, visit_id::text, patient_id::text, clinic_id::text,
				room, status, COALESCE(notes_enc, ''::bytea), COALESCE(notes_key_version, 0),
				version, opened_at, notes_recorded_at
			FROM consultation.consultations
			WHERE consultation_id = $1::uuid
		`, canonicalID).Scan(
			&consultationID,
			&visitID,
			&patientID,
			&clinicID,
			&room,
			&status,
			&notesEnc,
			&notesKeyVersion,
			&version,
			&openedAt,
			&notesRecordedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrConsultationNotFound
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return public.ErrConsultationNotFound
			}
			return err
		}

		notes, err := h.decryptNotes(ctx, tx, sessions, patientID, notesKeyVersion, notesEnc)
		if err != nil {
			return err
		}
		summary := &queries.Consultation{
			ConsultationId: consultationID,
			VisitId:        visitID,
			PatientId:      patientID,
			ClinicId:       clinicID,
			Room:           room,
			Status:         status,
			Notes:          notes,
			Version:        version,
			OpenedAt:       timestampOrNil(openedAt.Time),
		}
		if notesRecordedAt.Valid {
			summary.NotesRecordedAt = timestampOrNil(notesRecordedAt.Time)
		}
		result = summary
		return nil
	})
	if err != nil {
		return nil, MapError(err)
	}
	return &queries.GetConsultationResponse{Consultation: result}, nil
}

func (h *GetConsultationHandler) decryptNotes(
	ctx context.Context,
	tx pgx.Tx,
	sessions *persistence.SessionCache,
	patientID string,
	keyVersion int,
	ciphertext []byte,
) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	plaintext, err := persistence.DecryptStringWithKeyVersion(
		ctx,
		tx,
		h.keys,
		h.env,
		sessions,
		persistence.PatientScope,
		patientID,
		keyVersion,
		string(ciphertext),
	)
	if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return plaintext, nil
}
