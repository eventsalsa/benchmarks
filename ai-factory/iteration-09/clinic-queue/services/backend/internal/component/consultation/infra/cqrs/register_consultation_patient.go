package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
)

type RegisterConsultationPatientHandler struct {
	bundle *conspersistence.Bundle
}

func NewRegisterConsultationPatientHandler(bundle *conspersistence.Bundle) *RegisterConsultationPatientHandler {
	return &RegisterConsultationPatientHandler{bundle: bundle}
}

func (h *RegisterConsultationPatientHandler) Handle(ctx context.Context, cmd publiccommands.RegisterConsultationPatient) error {
	patientID := strings.TrimSpace(cmd.PatientID)
	return cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.bundle.ConsultationPatient.LoadTx(ctx, tx, patientID)
		if err != nil {
			return err
		}
		state := domain.FoldConsultationPatientState(patientID, events)
		if state.Status == domain.ConsultationPatientStatusErased {
			return domain.ErrConsultationPatientErased
		}
		destroyed, err := h.bundle.KeyStore.IsDestroyed(ctx, tx, conspersistence.PatientKeyScope, patientID)
		if err != nil {
			return err
		}
		if destroyed {
			return domain.ErrConsultationPatientErased
		}
		domainEvents, err := domain.DecideRegisterConsultationPatient(state, domain.RegisterConsultationPatient{
			PatientID:   cmd.PatientID,
			FullName:    cmd.FullName,
			DateOfBirth: cmd.DateOfBirth,
			Email:       cmd.Email,
			Phone:       cmd.Phone,
			SyncedAt:    cmd.SyncedAt,
		})
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		if _, err := h.bundle.KeyStore.CreateKey(ctx, tx, conspersistence.PatientKeyScope, patientID); err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrConsultationPatientErased
			}
			if errors.Is(err, encryption.ErrKeyExists) {
				reloaded, _, err := h.bundle.ConsultationPatient.LoadTx(ctx, tx, patientID)
				if err != nil {
					return err
				}
				switch domain.FoldConsultationPatientState(patientID, reloaded).Status {
				case domain.ConsultationPatientStatusRegistered:
					return nil
				case domain.ConsultationPatientStatusErased:
					return domain.ErrConsultationPatientErased
				default:
					return cqrspersistence.ErrConcurrencyConflict
				}
			}
			return err
		}
		return h.bundle.ConsultationPatient.AppendTx(ctx, tx, patientID, version, domainEvents)
	})
}
