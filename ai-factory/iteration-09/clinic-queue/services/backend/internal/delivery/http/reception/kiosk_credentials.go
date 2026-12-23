package reception

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

func (h *Handler) IssueKioskCredential(ctx context.Context, req *ogen.IssueKioskCredentialRequest) (ogen.IssueKioskCredentialRes, error) {
	rawCredentialID := req.CredentialId.Or("")
	credentialID := strings.TrimSpace(rawCredentialID)
	if rawCredentialID == "" {
		credentialID = uuid.NewString()
	}
	kioskID := strings.TrimSpace(req.KioskId)
	locationID := strings.TrimSpace(req.LocationId)
	secret, err := shared.GenerateKioskSecret()
	if err != nil {
		return nil, err
	}
	err = h.commands.Dispatch(ctx, publiccommands.IssueKioskCredential{
		CredentialID: credentialID,
		KioskID:      kioskID,
		LocationID:   locationID,
		SecretHash:   shared.HashKioskSecret(h.kioskKey, secret),
		IssuedAt:     h.now(),
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.KioskCredentialSecretResponse{
		CredentialId: credentialID,
		KioskId:      kioskID,
		LocationId:   locationID,
		KeyVersion:   1,
		Secret:       secret,
	}, nil
}

func (h *Handler) RotateKioskCredential(ctx context.Context, params ogen.RotateKioskCredentialParams) (ogen.RotateKioskCredentialRes, error) {
	secret, err := shared.GenerateKioskSecret()
	if err != nil {
		return nil, err
	}
	err = h.commands.Dispatch(ctx, publiccommands.RotateKioskCredential{
		CredentialID: params.CredentialId,
		SecretHash:   shared.HashKioskSecret(h.kioskKey, secret),
		RotatedAt:    h.now(),
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	view, err := query.Execute[publicqueries.KioskCredentialView](ctx, h.queries, publicqueries.GetKioskCredential{CredentialID: params.CredentialId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.KioskCredentialSecretResponse{
		CredentialId: view.CredentialID,
		KioskId:      view.KioskID,
		LocationId:   view.LocationID,
		KeyVersion:   view.KeyVersion,
		Secret:       secret,
	}, nil
}

func (h *Handler) GetKioskCredential(ctx context.Context, params ogen.GetKioskCredentialParams) (ogen.GetKioskCredentialRes, error) {
	view, err := query.Execute[publicqueries.KioskCredentialView](ctx, h.queries, publicqueries.GetKioskCredential{CredentialID: params.CredentialId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	resp := &ogen.KioskCredentialResponse{
		CredentialId: view.CredentialID,
		KioskId:      view.KioskID,
		LocationId:   view.LocationID,
		KeyVersion:   view.KeyVersion,
		IssuedAt:     view.IssuedAt,
	}
	if view.RotatedAt != nil {
		resp.RotatedAt = ogen.NewOptNilDateTime(*view.RotatedAt)
	}
	return resp, nil
}
