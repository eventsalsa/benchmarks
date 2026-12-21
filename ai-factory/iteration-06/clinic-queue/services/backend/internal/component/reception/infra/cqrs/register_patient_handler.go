package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/commands"
)

// RegisterPatientHandler handles public RegisterPatient commands.
type RegisterPatientHandler struct {
	repo *persistence.PatientRepository
	keys *encryptionpostgres.Store
}

// NewRegisterPatientHandler constructs the RegisterPatient command handler.
func NewRegisterPatientHandler(
	repo *persistence.PatientRepository,
	keys *encryptionpostgres.Store,
) *RegisterPatientHandler {
	if repo == nil || keys == nil {
		panic("reception cqrs: repo and keystore are required")
	}
	return &RegisterPatientHandler{repo: repo, keys: keys}
}

// Handle executes RegisterPatient in a single transaction that creates the
// patient's subject DEK, appends PatientRegistered, and updates patient_directory.
func (h *RegisterPatientHandler) Handle(ctx context.Context, cmd *commands.RegisterPatient) error {
	patientID, ok := canonicalUUID(cmd.GetPatientId())
	if !ok {
		return public.ErrMissingPatientDetails
	}
	_, err := h.repo.Execute(ctx, patientID, func(state domain.Patient) ([]any, error) {
		return domain.DecideRegisterPatient(state, domain.RegisterPatient{
			PatientID:    patientID,
			FullName:     cmd.GetFullName(),
			Email:        cmd.GetEmail(),
			Phone:        cmd.GetPhone(),
			RegisteredAt: timeOrNow(cmd.GetRegisteredAt()),
		})
	}, persistence.PatientHooks{
		BeforeAppend: func(ctx context.Context, tx pgx.Tx, id string) error {
			if _, err := h.keys.CreateKey(ctx, tx, persistence.PatientScope, id); err != nil {
				if errors.Is(err, encryption.ErrKeyDestroyed) {
					return public.ErrPatientKeyDestroyed
				}
				return err
			}
			return nil
		},
	})
	return MapError(err)
}
