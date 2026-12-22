package cqrs

import (
	"context"
	"errors"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/infra/persistence"
	"clinic-queue/backend/internal/component/reception/public"
	"clinic-queue/backend/internal/component/reception/public/queries"
)

// GetPatientSummaryHandler serves the patient directory read model.
type GetPatientSummaryHandler struct {
	DB   eventsalsaenc.TxBeginner
	Keys *persistence.Keys
}

// Handle loads and decrypts a patient summary from the read model.
func (h *GetPatientSummaryHandler) Handle(
	ctx context.Context,
	q queries.GetPatientSummary,
) (queries.PatientSummary, error) {
	var summary queries.PatientSummary
	var fullNameCipher, contactCipher string
	err := eventsalsaenc.InReadTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
SELECT patient_id, full_name_cipher, contact_info_cipher, erased
FROM reception.patients
WHERE patient_id = $1`, q.PatientID)
		var erased bool
		if err := row.Scan(&summary.PatientID, &fullNameCipher, &contactCipher, &erased); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrPatientNotFound
			}
			return err
		}
		if erased {
			return public.ErrPatientErased
		}
		sessions := persistence.NewSessionCache(h.Keys.Envelope)
		defer sessions.Close()
		fullName, err := h.Keys.DecodeField(ctx, tx, sessions, persistence.PatientKeyScope, q.PatientID, "read_full_name", fullNameCipher, false)
		if err != nil {
			return err
		}
		contact, err := h.Keys.DecodeField(ctx, tx, sessions, persistence.PatientKeyScope, q.PatientID, "read_contact_info", contactCipher, false)
		if err != nil {
			return err
		}
		summary.FullName = fullName
		summary.ContactInfo = contact
		summary.Erased = erased
		return nil
	})
	if err != nil {
		return queries.PatientSummary{}, err
	}
	return summary, nil
}
