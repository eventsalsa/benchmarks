package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

type RegisterPatientHandler struct {
	bundle *recpersistence.Bundle
}

func NewRegisterPatientHandler(bundle *recpersistence.Bundle) *RegisterPatientHandler {
	return &RegisterPatientHandler{bundle: bundle}
}

func (h *RegisterPatientHandler) Handle(ctx context.Context, cmd publiccommands.RegisterPatient) error {
	patientID := strings.TrimSpace(cmd.PatientID)
	return cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.bundle.Patients.LoadTx(ctx, tx, patientID)
		if err != nil {
			return err
		}
		state := domain.FoldPatientState(patientID, events)
		domainEvents, err := domain.DecideRegisterPatient(state, domain.RegisterPatient{
			PatientID:    cmd.PatientID,
			FullName:     cmd.FullName,
			DateOfBirth:  cmd.DateOfBirth,
			Email:        cmd.Email,
			Phone:        cmd.Phone,
			RegisteredAt: cmd.RegisteredAt,
		})
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		email := strings.ToLower(strings.TrimSpace(cmd.Email))
		if email != "" {
			bidx := []byte(h.bundle.Hasher.Hash(email))
			var existingID string
			err := tx.QueryRow(ctx, `
				SELECT patient_id FROM reception.patient_directory
				WHERE email_bidx = $1 AND status = 'active' AND patient_id <> $2`,
				bidx, patientID).Scan(&existingID)
			if err == nil {
				return domain.ErrDuplicatePatientEmail
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if _, err := h.bundle.KeyStore.CreateKey(ctx, tx, recpersistence.PatientKeyScope, patientID); err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) || errors.Is(err, encryption.ErrKeyExists) {
				return domain.ErrPatientAlreadyExists
			}
			return err
		}
		if err := h.bundle.Patients.AppendTx(ctx, tx, patientID, version, domainEvents); err != nil {
			if recpersistence.IsUniqueViolation(err) {
				return domain.ErrDuplicatePatientEmail
			}
			return err
		}
		return nil
	})
}
