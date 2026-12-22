package cqrs

import (
	"context"
	"encoding/json"
	"errors"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/infra/persistence"
	"clinic-queue/backend/internal/component/consultation/public"
	"clinic-queue/backend/internal/component/consultation/public/queries"
)

// GetConsultationSummaryHandler serves the consultation directory read model.
type GetConsultationSummaryHandler struct {
	DB   eventsalsaenc.TxBeginner
	Keys *persistence.Keys
}

// Handle loads and decrypts a consultation summary with zero-redaction after erasure.
func (h *GetConsultationSummaryHandler) Handle(
	ctx context.Context,
	q queries.GetConsultationSummary,
) (queries.ConsultationSummary, error) {
	var summary queries.ConsultationSummary
	err := eventsalsaenc.InReadTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		var displayCipher string
		var notesRaw []byte
		row := tx.QueryRow(ctx, `
SELECT consultation_id, patient_id, room, patient_display_name_cipher, notes_cipher, completed, erased
FROM consultation.consultations
WHERE consultation_id = $1`, q.ConsultationID)
		if err := row.Scan(
			&summary.ConsultationID,
			&summary.PatientID,
			&summary.Room,
			&displayCipher,
			&notesRaw,
			&summary.Completed,
			&summary.Erased,
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrConsultationNotFound
			}
			return err
		}
		if summary.Erased {
			return public.ErrPatientErased
		}
		var notesCipher []string
		if len(notesRaw) > 0 {
			if err := json.Unmarshal(notesRaw, &notesCipher); err != nil {
				return err
			}
		}
		sessions := persistence.NewSessionCache(h.Keys.Envelope)
		defer sessions.Close()
		key, err := h.Keys.Store.GetActiveKey(ctx, tx, persistence.PatientKeyScope, summary.PatientID)
		if err != nil && !errors.Is(err, encryption.ErrKeyNotFound) {
			return err
		}
		if errors.Is(err, encryption.ErrKeyNotFound) {
			key = nil
		}
		displayName, err := h.Keys.DecodeErasableWithKey(ctx, sessions, key, summary.PatientID, "read_patient_display_name", displayCipher)
		if err != nil {
			return err
		}
		summary.PatientDisplayName = displayName
		summary.Notes = make([]string, 0, len(notesCipher))
		for _, encoded := range notesCipher {
			note, err := h.Keys.DecodeErasableWithKey(ctx, sessions, key, summary.PatientID, "read_note_text", encoded)
			if err != nil {
				return err
			}
			summary.Notes = append(summary.Notes, note)
		}
		return nil
	})
	if err != nil {
		return queries.ConsultationSummary{}, err
	}
	return summary, nil
}
