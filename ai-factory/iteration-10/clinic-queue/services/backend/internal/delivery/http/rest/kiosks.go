package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"

	receptionCommands "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

func (h *Handler) IssueKioskCredential(ctx context.Context, req *gen.IssueKioskCredentialRequest) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.IssueKioskCredentialV1{
		CredentialID:   req.CredentialID,
		KioskLabel:     req.KioskLabel,
		SecretMaterial: req.SecretMaterial,
		IssuedAt:       time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: req.CredentialID}, nil
}

func (h *Handler) GetKioskCredential(ctx context.Context, params gen.GetKioskCredentialParams) (*gen.KioskCredentialResponse, error) {
	dto, err := query.Execute[receptionQueries.KioskCredentialDTO](ctx, h.queryBus, receptionQueries.GetKioskCredentialV1{
		CredentialID: params.CredentialId,
	})
	if err != nil {
		return nil, err
	}
	return &gen.KioskCredentialResponse{
		CredentialID: dto.CredentialID,
		KioskLabel:   dto.KioskLabel,
		KeyVersion:   dto.KeyVersion,
		Revoked:      dto.Revoked,
		RevokeReason: gen.NewOptString(dto.RevokeReason),
		IssuedAt:     dto.IssuedAt,
		RotatedAt:    optNilDateTime(dto.RotatedAt),
		RevokedAt:    optNilDateTime(dto.RevokedAt),
	}, nil
}

func (h *Handler) RotateKioskCredential(ctx context.Context, req *gen.RotateKioskCredentialRequest, params gen.RotateKioskCredentialParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.RotateKioskCredentialV1{
		CredentialID:   params.CredentialId,
		SecretMaterial: req.SecretMaterial,
		RotatedAt:      time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.CredentialId}, nil
}

func (h *Handler) RevokeKioskCredential(ctx context.Context, req *gen.RevokeKioskCredentialRequest, params gen.RevokeKioskCredentialParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.RevokeKioskCredentialV1{
		CredentialID: params.CredentialId,
		Reason:       req.Reason,
		RevokedAt:    time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.CredentialId}, nil
}
