package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/commands"
)

type startDomainHandler struct {
	inner command.Handler[domain.StartConsultation]
}

func (h *startDomainHandler) Handle(ctx context.Context, cmd domain.StartConsultation) error {
	if strings.TrimSpace(cmd.ConsultationID) == "" {
		return domain.ErrInvalidStart
	}
	return h.inner.Handle(ctx, cmd)
}

func NewStartConsultationHandler(repo *persistence.ConsultationRepository) (command.Handler[domain.StartConsultation], error) {
	decider := cqrspersistence.Decider[domain.Consultation, any]{
		Initial: domain.Initial,
		Evolve:  domain.Evolve,
	}
	adapter := cqrspersistence.FromEventRepository[domain.Consultation, any](repo, decider)
	inner, err := cqrspersistence.NewCommandHandler[domain.Consultation, any, domain.StartConsultation](
		adapter,
		func(cmd domain.StartConsultation) string { return strings.TrimSpace(cmd.ConsultationID) },
		domain.DecideStartConsultation,
	)
	if err != nil {
		return nil, err
	}
	return &startDomainHandler{inner: inner}, nil
}

type completeDomainHandler struct {
	inner command.Handler[domain.CompleteConsultation]
}

func (h *completeDomainHandler) Handle(ctx context.Context, cmd domain.CompleteConsultation) error {
	if strings.TrimSpace(cmd.ConsultationID) == "" {
		return domain.ErrConsultationNotStarted
	}
	return h.inner.Handle(ctx, cmd)
}

type CompleteConsultationHandler struct {
	inner command.Handler[domain.CompleteConsultation]
}

func NewCompleteConsultationHandler(repo *persistence.ConsultationRepository) (*CompleteConsultationHandler, error) {
	decider := cqrspersistence.Decider[domain.Consultation, any]{
		Initial: domain.Initial,
		Evolve:  domain.Evolve,
	}
	adapter := cqrspersistence.FromEventRepository[domain.Consultation, any](repo, decider)
	inner, err := cqrspersistence.NewCommandHandler[domain.Consultation, any, domain.CompleteConsultation](
		adapter,
		func(cmd domain.CompleteConsultation) string { return strings.TrimSpace(cmd.ConsultationID) },
		domain.DecideCompleteConsultation,
	)
	if err != nil {
		return nil, err
	}
	return &CompleteConsultationHandler{inner: &completeDomainHandler{inner: inner}}, nil
}

func (h *CompleteConsultationHandler) Handle(ctx context.Context, cmd commands.CompleteConsultation) error {
	return h.inner.Handle(ctx, domain.CompleteConsultation{
		ConsultationID: cmd.ConsultationID,
		PhysicianID:    cmd.PhysicianID,
		Disposition:    cmd.Disposition,
		CompletedAt:    cmd.CompletedAt,
	})
}

type handOverDomainHandler struct {
	inner command.Handler[domain.HandOverConsultation]
}

func (h *handOverDomainHandler) Handle(ctx context.Context, cmd domain.HandOverConsultation) error {
	if strings.TrimSpace(cmd.ConsultationID) == "" {
		return domain.ErrConsultationNotStarted
	}
	return h.inner.Handle(ctx, cmd)
}

type HandOverConsultationHandler struct {
	inner command.Handler[domain.HandOverConsultation]
}

func NewHandOverConsultationHandler(repo *persistence.ConsultationRepository) (*HandOverConsultationHandler, error) {
	decider := cqrspersistence.Decider[domain.Consultation, any]{
		Initial: domain.Initial,
		Evolve:  domain.Evolve,
	}
	adapter := cqrspersistence.FromEventRepository[domain.Consultation, any](repo, decider)
	inner, err := cqrspersistence.NewCommandHandler[domain.Consultation, any, domain.HandOverConsultation](
		adapter,
		func(cmd domain.HandOverConsultation) string { return strings.TrimSpace(cmd.ConsultationID) },
		domain.DecideHandOverConsultation,
	)
	if err != nil {
		return nil, err
	}
	return &HandOverConsultationHandler{inner: &handOverDomainHandler{inner: inner}}, nil
}

func (h *HandOverConsultationHandler) Handle(ctx context.Context, cmd commands.HandOverConsultation) error {
	return h.inner.Handle(ctx, domain.HandOverConsultation{
		ConsultationID:  cmd.ConsultationID,
		FromPhysicianID: cmd.FromPhysicianID,
		ToPhysicianID:   cmd.ToPhysicianID,
		Reason:          cmd.Reason,
		HandedOverAt:    cmd.HandedOverAt,
	})
}

func RegisterCommandHandlers(bus *command.Bus, repo *persistence.ConsultationRepository) error {
	start, err := NewStartConsultationHandler(repo)
	if err != nil {
		return err
	}
	if err := command.Register(bus, start); err != nil {
		return err
	}

	handOver, err := NewHandOverConsultationHandler(repo)
	if err != nil {
		return err
	}
	if err := command.Register(bus, handOver); err != nil {
		return err
	}

	complete, err := NewCompleteConsultationHandler(repo)
	if err != nil {
		return err
	}
	return command.Register(bus, complete)
}
