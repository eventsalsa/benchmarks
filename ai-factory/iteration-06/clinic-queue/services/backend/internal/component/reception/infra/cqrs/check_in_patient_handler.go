package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/commands"
)

// CheckInPatientHandler handles public CheckInPatient commands.
type CheckInPatientHandler struct {
	repo *persistence.ClinicQueueRepository
}

// NewCheckInPatientHandler constructs the CheckInPatient command handler.
func NewCheckInPatientHandler(repo *persistence.ClinicQueueRepository) *CheckInPatientHandler {
	if repo == nil {
		panic("reception cqrs: clinic queue repository is required")
	}
	return &CheckInPatientHandler{repo: repo}
}

// Handle validates the patient exists in the same-transaction directory table,
// then executes the idempotent FIFO check-in decision.
func (h *CheckInPatientHandler) Handle(ctx context.Context, cmd *commands.CheckInPatient) error {
	clinicID, okClinic := canonicalUUID(cmd.GetClinicId())
	visitID, okVisit := canonicalUUID(cmd.GetVisitId())
	patientID, okPatient := canonicalUUID(cmd.GetPatientId())
	if !okClinic || !okVisit || !okPatient {
		return public.ErrInvalidCheckIn
	}
	domainCmd := domain.CheckInPatient{
		ClinicID:    clinicID,
		VisitID:     visitID,
		PatientID:   patientID,
		CheckedInAt: timeOrNow(cmd.GetCheckedInAt()),
	}
	// Fail pure field validation before opening a transaction or querying by UUID.
	if _, err := domain.DecideCheckInPatient(domain.InitialClinicQueue(domainCmd.ClinicID), domainCmd); err != nil {
		return MapError(err)
	}
	_, err := h.repo.Execute(ctx, domainCmd.ClinicID, func(state domain.ClinicQueue) ([]any, error) {
		return domain.DecideCheckInPatient(state, domainCmd)
	}, persistence.ClinicQueueHooks{
		BeforeDecide: func(ctx context.Context, tx pgx.Tx, _ string) error {
			var erasedAt pgTimestamp
			err := tx.QueryRow(
				ctx,
				`SELECT erased_at FROM reception.patients WHERE patient_id = $1::uuid`,
				domainCmd.PatientID,
			).Scan(&erasedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return public.ErrUnknownPatient
			}
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
					return public.ErrUnknownPatient
				}
				return err
			}
			if erasedAt.Valid {
				return public.ErrPatientErased
			}
			return nil
		},
	})
	return MapError(err)
}
