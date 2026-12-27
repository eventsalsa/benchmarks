package delivery

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
)

const kioskSecretRandomBytes = 32

// IssueKioskCredential handles POST /v1/patients/{patientId}/kiosk-credentials.
func (h *APIHandler) IssueKioskCredential(ctx context.Context, req *openapi.IssueKioskCredentialRequest, params openapi.IssueKioskCredentialParams) (openapi.IssueKioskCredentialRes, error) {
	credID := uuid.New()
	if req.CredentialID.Set {
		credID = req.CredentialID.Value
	}
	raw := make([]byte, kioskSecretRandomBytes)
	if _, err := rand.Read(raw); err != nil {
		return (*openapi.IssueKioskCredentialBadRequest)(ptr(errResp("invalid_request", "could not issue credential"))), nil
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)

	err := h.cmdBus.Dispatch(ctx, &commandsv1.IssueKioskCredential{
		CredentialId: credID.String(),
		PatientId:    params.PatientId.String(),
		Secret:       secret,
		ExpiresAt:    timestamppb.New(req.ExpiresAt.UTC()),
		IssuedAt:     timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrInactive) || errors.Is(err, recpublic.ErrConflict) {
			return (*openapi.IssueKioskCredentialConflict)(ptr(errResp("conflict", "patient not active"))), nil
		}
		return (*openapi.IssueKioskCredentialBadRequest)(ptr(errResp("invalid_request", "invalid credential request"))), nil
	}
	return &openapi.IssuedKioskCredentialResponse{
		CredentialID: credID,
		PatientID:    params.PatientId,
		Secret:       secret,
		ExpiresAt:    req.ExpiresAt.UTC(),
	}, nil
}

// ListKioskCredentials handles GET /v1/patients/{patientId}/kiosk-credentials.
func (h *APIHandler) ListKioskCredentials(ctx context.Context, params openapi.ListKioskCredentialsParams) (openapi.ListKioskCredentialsRes, error) {
	view, err := query.Execute[*queriesv1.KioskCredentialListView](ctx, h.queryBus, &queriesv1.ListKioskCredentials{
		PatientId: params.PatientId.String(),
		Limit:     params.Limit.Value,
		Offset:    params.Offset.Value,
	})
	if err != nil {
		return (*openapi.ListKioskCredentialsBadRequest)(ptr(errResp("invalid_request", "invalid request"))), nil
	}
	out := make([]openapi.KioskCredentialResponse, 0, len(view.GetCredentials()))
	for _, c := range view.GetCredentials() {
		cid, err1 := uuid.Parse(c.GetCredentialId())
		pid, err2 := uuid.Parse(c.GetPatientId())
		if err1 != nil || err2 != nil {
			continue
		}
		item := openapi.KioskCredentialResponse{
			CredentialID:   cid,
			PatientID:      pid,
			Status:         c.GetStatus(),
			FailedAttempts: c.GetFailedAttempts(),
			RevokedReason:  optNilString(c.RevokedReason),
			ExpiresAt:      c.GetExpiresAt().AsTime().UTC(),
			IssuedAt:       c.GetIssuedAt().AsTime().UTC(),
			RevokedAt:      optNilDateTimeNull(),
		}
		if c.GetRevokedAt() != nil {
			item.RevokedAt = openapi.NewOptNilDateTime(c.GetRevokedAt().AsTime().UTC())
		}
		out = append(out, item)
	}
	return &openapi.KioskCredentialListResponse{Credentials: out}, nil
}

// VerifyKioskCredential handles POST /v1/kiosk-credentials/{credentialId}/verify.
// All authentication failures return a uniform opaque 401 response.
func (h *APIHandler) VerifyKioskCredential(ctx context.Context, req *openapi.VerifyKioskCredentialRequest, params openapi.VerifyKioskCredentialParams) (openapi.VerifyKioskCredentialRes, error) {
	outCtx, outcome := recpublic.WithVerifyOutcome(ctx)
	err := h.cmdBus.Dispatch(outCtx, &commandsv1.VerifyKioskCredential{
		CredentialId: params.CredentialId.String(),
		Secret:       req.Secret,
		VerifiedAt:   timestamppb.New(time.Now().UTC()),
	})
	if err != nil || !outcome.Matched {
		return (*openapi.VerifyKioskCredentialUnauthorized)(ptr(errResp("unauthorized", "invalid credential"))), nil
	}
	return &openapi.VerifyKioskCredentialResponse{
		CredentialID: params.CredentialId,
		Verified:     true,
	}, nil
}

// RevokeKioskCredential handles POST /v1/kiosk-credentials/{credentialId}/revoke.
func (h *APIHandler) RevokeKioskCredential(ctx context.Context, req openapi.OptRevokeKioskCredentialRequest, params openapi.RevokeKioskCredentialParams) (openapi.RevokeKioskCredentialRes, error) {
	reason := "manual"
	if req.Set && req.Value.Reason.Set {
		reason = req.Value.Reason.Value
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv1.RevokeKioskCredential{
		CredentialId: params.CredentialId.String(),
		Reason:       reason,
		RevokedAt:    timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		return (*openapi.RevokeKioskCredentialNotFound)(ptr(errResp("not_found", "credential not found"))), nil
	}
	return &openapi.RevokeKioskCredentialNoContent{}, nil
}
