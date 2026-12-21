package cqrs

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

func (h *QueryHandlers) handleGetFollowUp(ctx context.Context, req *public.GetFollowUp) (*public.FollowUpView, error) {
	followUpID := strings.TrimSpace(req.GetFollowUpId())
	if followUpID == "" {
		return nil, public.ErrInvalidRequest
	}
	var view *public.FollowUpView
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		decryptor := persistence.NewFieldDecryptor(tx, h.keyStore, h.env)
		defer decryptor.Close()

		var (
			id             string
			consultationID string
			patientID      string
			scheduledFor   string
			ciphertext     string
			status         string
			reasonCode     string
			updatedAt      string
		)
		scanErr := tx.QueryRow(txCtx, `
			SELECT follow_up_id, consultation_id, patient_id, scheduled_for,
			       instructions_ciphertext, status, reason_code, updated_at
			FROM consultation.follow_up_schedule
			WHERE follow_up_id = $1`, followUpID).Scan(
			&id, &consultationID, &patientID, &scheduledFor,
			&ciphertext, &status, &reasonCode, &updatedAt,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrFollowUpNotFound
		}
		if scanErr != nil {
			return scanErr
		}

		instructions := ""
		patientErased := false
		if ciphertext != "" {
			decrypted, redacted, decryptErr := decryptor.DecryptFollowUpInstructions(txCtx, patientID, []byte(ciphertext))
			if decryptErr != nil {
				return decryptErr
			}
			instructions = decrypted
			patientErased = redacted
		}

		view = &public.FollowUpView{
			FollowUpId:     id,
			ConsultationId: consultationID,
			PatientId:      patientID,
			ScheduledFor:   public.StringToTimestamp(scheduledFor),
			Instructions:   instructions,
			Status:         status,
			ReasonCode:     reasonCode,
			UpdatedAt:      public.StringToTimestamp(updatedAt),
			PatientErased:  patientErased,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}
