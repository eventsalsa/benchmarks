package cqrs

import (
	"context"
	"errors"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/infra/persistence"
	"clinic-queue/backend/internal/component/consultation/public"
	"clinic-queue/backend/internal/component/consultation/public/queries"
)

// GetFollowUpHandler serves the follow-up directory read model.
type GetFollowUpHandler struct {
	DB   eventsalsaenc.TxBeginner
	Keys *persistence.Keys
}

// Handle loads and decrypts a follow-up with zero-redaction after erasure.
func (h *GetFollowUpHandler) Handle(
	ctx context.Context,
	q queries.GetFollowUp,
) (queries.FollowUp, error) {
	var followUp queries.FollowUp
	err := eventsalsaenc.InReadTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		keyCache := make(map[string]*encryption.EncryptedKey)
		keyLoaded := make(map[string]bool)
		activeKey := func(patientID string) (*encryption.EncryptedKey, error) {
			if keyLoaded[patientID] {
				return keyCache[patientID], nil
			}
			keyLoaded[patientID] = true
			key, err := h.Keys.Store.GetActiveKey(ctx, tx, persistence.PatientKeyScope, patientID)
			if err != nil {
				if errors.Is(err, encryption.ErrKeyNotFound) {
					keyCache[patientID] = nil
					return nil, nil
				}
				return nil, err
			}
			keyCache[patientID] = key
			return key, nil
		}
		var reasonCipher string
		row := tx.QueryRow(ctx, `
SELECT follow_up_id, patient_id, consultation_id, reason_cipher, scheduled_for, scheduled_at, status
FROM consultation.follow_ups
WHERE follow_up_id = $1`, q.FollowUpID)
		if err := row.Scan(
			&followUp.FollowUpID,
			&followUp.PatientID,
			&followUp.ConsultationID,
			&reasonCipher,
			&followUp.ScheduledFor,
			&followUp.ScheduledAt,
			&followUp.Status,
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrFollowUpNotFound
			}
			return err
		}
		sessions := persistence.NewSessionCache(h.Keys.Envelope)
		defer sessions.Close()
		key, err := activeKey(followUp.PatientID)
		if err != nil {
			return err
		}
		reason, err := h.Keys.DecodeErasableWithKey(ctx, sessions, key, followUp.PatientID, "read_reason", reasonCipher)
		if err != nil {
			return err
		}
		followUp.Reason = reason
		return nil
	})
	if err != nil {
		return queries.FollowUp{}, err
	}
	return followUp, nil
}
