package delivery

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// IssueKioskCredential issues a high-entropy kiosk credential and returns the plaintext secret strictly once.
func (h *Handler) IssueKioskCredential(ctx context.Context, req *oas.IssueKioskCredentialRequest) (oas.IssueKioskCredentialRes, error) {
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return nil, err
	}
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	credID := uuid.New()
	issuedAt := time.Now().UTC()

	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.IssueKioskCredential{
		CredentialId: credID.String(),
		KioskId:      req.KioskID,
		Label:        req.Label,
		Secret:       secret,
		ExpiresAt:    timestamppb.New(req.ExpiresAt.UTC()),
		IssuedAt:     timestamppb.New(issuedAt),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrInvalidInput) {
			return (*oas.IssueKioskCredentialUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		}
		return nil, err
	}
	return &oas.IssueKioskCredentialResponse{
		CredentialID: credID,
		KioskID:      req.KioskID,
		Label:        req.Label,
		Secret:       secret,
		ExpiresAt:    req.ExpiresAt.UTC(),
		IssuedAt:     issuedAt,
	}, nil
}

// ListKioskCredentials returns metadata only (never secrets or hashes).
func (h *Handler) ListKioskCredentials(ctx context.Context, params oas.ListKioskCredentialsParams) (oas.ListKioskCredentialsRes, error) {
	limit := int32(pagination.DefaultPageSize)
	if params.Limit.Set {
		limit = safeInt32(params.Limit.Value)
	}
	offset := int32(0)
	if params.Offset.Set {
		offset = safeInt32(params.Offset.Value)
	}
	var status *string
	if params.Status.Set {
		v := params.Status.Value
		status = &v
	}
	res, err := query.Execute[*receptionqueriesv1.KioskCredentialList](ctx, h.queryBus, &receptionqueriesv1.ListKioskCredentials{
		Status: status,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrInvalidInput) {
			return (*oas.ListKioskCredentialsBadRequest)(ptrErr("bad_request", "invalid query")), nil
		}
		return nil, err
	}
	items := make([]oas.KioskCredentialViewResponse, 0, len(res.GetItems()))
	for _, r := range res.GetItems() {
		id, _ := uuid.Parse(r.GetCredentialId())
		item := oas.KioskCredentialViewResponse{
			CredentialID: id,
			KioskID:      r.GetKioskId(),
			Label:        r.GetLabel(),
			Status:       r.GetStatus(),
			ExpiresAt:    r.GetExpiresAt().AsTime().UTC(),
			IssuedAt:     r.GetIssuedAt().AsTime().UTC(),
		}
		if r.GetLastVerifiedAt() != nil && r.GetLastVerifiedAt().IsValid() {
			item.LastVerifiedAt = oas.NewOptNilDateTime(r.GetLastVerifiedAt().AsTime().UTC())
		} else {
			item.LastVerifiedAt = oas.OptNilDateTime{Null: true}
		}
		items = append(items, item)
	}
	return &oas.KioskCredentialListResponse{Items: items, Total: res.GetTotal()}, nil
}

// VerifyKioskCredential verifies a kiosk credential without disclosing which check failed.
func (h *Handler) VerifyKioskCredential(ctx context.Context, req *oas.VerifyKioskCredentialRequest) (oas.VerifyKioskCredentialRes, error) {
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.VerifyKioskCredential{
		CredentialId: req.CredentialID.String(),
		Secret:       req.Secret,
		VerifiedAt:   timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrUnauthorized) {
			return (*oas.VerifyKioskCredentialUnauthorized)(ptrErr("unauthorized", "invalid or inactive credential")), nil
		}
		return nil, err
	}
	return &oas.VerifyKioskCredentialResponse{
		CredentialID: req.CredentialID,
		Verified:     true,
	}, nil
}
