package cqrs

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/persistence"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/commands"
)

// KeyringInvalidator scrubs cached DEKs from a keyring after an erasure transaction commits.
type KeyringInvalidator interface {
	Invalidate()
}

type CheckInPatientHandler struct {
	pool     cqrspostgres.TxBeginner
	repo     *persistence.TriageRepository
	keyStore *encpostgres.Store
}

func NewCheckInPatientHandler(
	pool cqrspostgres.TxBeginner,
	repo *persistence.TriageRepository,
	keyStore *encpostgres.Store,
) *CheckInPatientHandler {
	return &CheckInPatientHandler{
		pool:     pool,
		repo:     repo,
		keyStore: keyStore,
	}
}

func (h *CheckInPatientHandler) Handle(ctx context.Context, cmd commands.CheckInPatient) error {
	targetID := strings.TrimSpace(cmd.TicketID)
	if targetID == "" {
		return domain.ErrInvalidCheckIn
	}
	patientID := strings.TrimSpace(cmd.PatientID)
	domainCmd := domain.CheckInPatient{
		TicketID:     cmd.TicketID,
		PatientID:    cmd.PatientID,
		PatientName:  cmd.PatientName,
		ContactPhone: cmd.ContactPhone,
		Complaint:    cmd.Complaint,
		CheckedInAt:  cmd.CheckedInAt,
	}

	return cqrspostgres.InTx(ctx, h.pool, func(txCtx context.Context, tx pgx.Tx) error {
		events, version, err := h.repo.LoadTx(txCtx, tx, targetID)
		if err != nil {
			return err
		}
		state := domain.Initial(targetID)
		for i := range events {
			state = domain.Evolve(state, events[i])
		}
		emitted, err := domain.DecideCheckInPatient(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}

		var erased bool
		if err := tx.QueryRow(txCtx, `
			SELECT EXISTS(SELECT 1 FROM triage_erased_patients WHERE patient_id = $1)
		`, patientID).Scan(&erased); err != nil {
			return fmt.Errorf("check triage_erased_patients: %w", err)
		}
		if erased {
			return domain.ErrPatientContactErased
		}

		if _, err := h.keyStore.CreateKey(txCtx, tx, persistence.ContactPhoneScope, patientID); err != nil &&
			!errors.Is(err, encryption.ErrKeyExists) {
			return fmt.Errorf("create patient contact key: %w", err)
		}

		return h.repo.AppendTx(txCtx, tx, targetID, version, emitted)
	})
}

type AssessTriageHandler struct {
	inner command.Handler[domain.AssessTriage]
}

type assessDomainHandler struct {
	inner command.Handler[domain.AssessTriage]
}

func (h *assessDomainHandler) Handle(ctx context.Context, cmd domain.AssessTriage) error {
	if strings.TrimSpace(cmd.TicketID) == "" {
		return domain.ErrTicketNotCheckedIn
	}
	return h.inner.Handle(ctx, cmd)
}

func NewAssessTriageHandler(repo *persistence.TriageRepository) (*AssessTriageHandler, error) {
	decider := cqrspersistence.Decider[domain.TriageTicket, any]{
		Initial: domain.Initial,
		Evolve:  domain.Evolve,
	}
	adapter := cqrspersistence.FromEventRepository[domain.TriageTicket, any](repo, decider)
	inner, err := cqrspersistence.NewCommandHandler[domain.TriageTicket, any, domain.AssessTriage](
		adapter,
		func(cmd domain.AssessTriage) string { return strings.TrimSpace(cmd.TicketID) },
		domain.DecideAssessTriage,
	)
	if err != nil {
		return nil, err
	}
	return &AssessTriageHandler{inner: &assessDomainHandler{inner: inner}}, nil
}

func (h *AssessTriageHandler) Handle(ctx context.Context, cmd commands.AssessTriage) error {
	return h.inner.Handle(ctx, domain.AssessTriage{
		TicketID:       cmd.TicketID,
		Priority:       cmd.Priority,
		HeartRateBPM:   cmd.HeartRateBPM,
		TemperatureC10: cmd.TemperatureC10,
		AssessedBy:     cmd.AssessedBy,
		AssessedAt:     cmd.AssessedAt,
	})
}

type ErasePatientContactHandler struct {
	pool        cqrspostgres.TxBeginner
	repo        *persistence.TriageRepository
	invalidator KeyringInvalidator
}

func NewErasePatientContactHandler(
	pool cqrspostgres.TxBeginner,
	repo *persistence.TriageRepository,
	invalidator KeyringInvalidator,
) *ErasePatientContactHandler {
	return &ErasePatientContactHandler{
		pool:        pool,
		repo:        repo,
		invalidator: invalidator,
	}
}

func (h *ErasePatientContactHandler) Handle(ctx context.Context, cmd commands.ErasePatientContact) error {
	targetID := strings.TrimSpace(cmd.TicketID)
	if targetID == "" {
		return domain.ErrTicketNotCheckedIn
	}

	err := cqrspostgres.InTx(ctx, h.pool, func(txCtx context.Context, tx pgx.Tx) error {
		events, version, err := h.repo.LoadTx(txCtx, tx, targetID)
		if err != nil {
			return err
		}
		state := domain.Initial(targetID)
		for i := range events {
			state = domain.Evolve(state, events[i])
		}
		emitted, err := domain.DecideErasePatientContact(state, domain.ErasePatientContact{
			TicketID: targetID,
			ErasedAt: cmd.ErasedAt,
		})
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		return h.repo.AppendTx(txCtx, tx, targetID, version, emitted)
	})
	if err != nil {
		return err
	}
	h.invalidator.Invalidate()
	return nil
}

func RegisterCommandHandlers(
	bus *command.Bus,
	pool cqrspostgres.TxBeginner,
	repo *persistence.TriageRepository,
	keyStore *encpostgres.Store,
	invalidator KeyringInvalidator,
) error {
	checkIn := NewCheckInPatientHandler(pool, repo, keyStore)
	if err := command.Register(bus, checkIn); err != nil {
		return err
	}

	assess, err := NewAssessTriageHandler(repo)
	if err != nil {
		return err
	}
	if err := command.Register(bus, assess); err != nil {
		return err
	}

	erase := NewErasePatientContactHandler(pool, repo, invalidator)
	return command.Register(bus, erase)
}
