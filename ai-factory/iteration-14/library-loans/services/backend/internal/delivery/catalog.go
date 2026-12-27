package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func (h *Handler) RegisterCopy(ctx context.Context, req *openapi.RegisterCopyRequest) (openapi.RegisterCopyRes, error) {
	id := uuid.New().String()
	if req.CopyID.Set {
		id = req.CopyID.Value.String()
	}
	err := h.catalogCmd.Dispatch(ctx, &cmdv1.RegisterCopy{
		CopyId:       id,
		Isbn:         req.Isbn,
		Title:        req.Title,
		Author:       req.Author,
		Branch:       req.Branch,
		RegisteredAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrInvalidRequest):
				return &openapi.RegisterCopyBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, catalogpub.ErrConflict):
				return &openapi.RegisterCopyConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.CopyView](ctx, h.catalogQry, &qryv1.GetCopy{CopyId: id})
	if err != nil {
		return nil, err
	}
	return toOAPICopy(view), nil
}

func (h *Handler) ListCopies(ctx context.Context, params openapi.ListCopiesParams) (openapi.ListCopiesRes, error) {
	q := &qryv1.ListCopies{
		Limit:  clampInt32(params.Limit.Or(50)),
		Offset: clampInt32(params.Offset.Or(0)),
	}
	if params.Status.Set {
		s := string(params.Status.Value)
		q.Status = &s
	}
	if params.Isbn.Set {
		v := params.Isbn.Value
		q.Isbn = &v
	}
	if params.Branch.Set {
		v := params.Branch.Value
		q.Branch = &v
	}
	resp, err := query.Execute[*qryv1.ListCopiesResponse](ctx, h.catalogQry, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.CopyResponse, 0, len(resp.GetCopies()))
	for _, c := range resp.GetCopies() {
		out = append(out, *toOAPICopy(c))
	}
	return &openapi.ListCopiesResponse{Copies: out, Total: int(resp.GetTotal())}, nil
}

func (h *Handler) GetCopy(ctx context.Context, params openapi.GetCopyParams) (openapi.GetCopyRes, error) {
	view, err := query.Execute[*qryv1.CopyView](ctx, h.catalogQry, &qryv1.GetCopy{CopyId: params.CopyID.String()})
	if err != nil {
		switch {
		case errors.Is(err, catalogpub.ErrInvalidRequest):
			return &openapi.GetCopyBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
		case errors.Is(err, catalogpub.ErrNotFound):
			return &openapi.GetCopyNotFound{Error: errDetail("not_found", "resource not found")}, nil
		default:
			return nil, err
		}
	}
	return toOAPICopy(view), nil
}

func (h *Handler) ReleaseCopyFromQuarantine(ctx context.Context, params openapi.ReleaseCopyFromQuarantineParams) (openapi.ReleaseCopyFromQuarantineRes, error) {
	id := params.CopyID.String()
	err := h.catalogCmd.Dispatch(ctx, &cmdv1.ReleaseCopyFromQuarantine{
		CopyId:     id,
		OccurredAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrInvalidRequest):
				return &openapi.ReleaseCopyFromQuarantineBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, catalogpub.ErrNotFound):
				return &openapi.ReleaseCopyFromQuarantineNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, catalogpub.ErrConflict):
				return &openapi.ReleaseCopyFromQuarantineConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.CopyView](ctx, h.catalogQry, &qryv1.GetCopy{CopyId: id})
	if err != nil {
		return nil, err
	}
	return toOAPICopy(view), nil
}

func (h *Handler) RetireCopy(ctx context.Context, req *openapi.RetireCopyRequest, params openapi.RetireCopyParams) (openapi.RetireCopyRes, error) {
	id := params.CopyID.String()
	err := h.catalogCmd.Dispatch(ctx, &cmdv1.RetireCopy{
		CopyId:     id,
		Reason:     req.Reason,
		OccurredAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrInvalidRequest):
				return &openapi.RetireCopyBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, catalogpub.ErrNotFound):
				return &openapi.RetireCopyNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, catalogpub.ErrConflict):
				return &openapi.RetireCopyConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.CopyView](ctx, h.catalogQry, &qryv1.GetCopy{CopyId: id})
	if err != nil {
		return nil, err
	}
	return toOAPICopy(view), nil
}

func toOAPICopy(c *qryv1.CopyView) *openapi.CopyResponse {
	r := &openapi.CopyResponse{
		CopyID:       mustParseUUID(c.GetCopyId()),
		Isbn:         c.GetIsbn(),
		Title:        c.GetTitle(),
		Author:       c.GetAuthor(),
		Branch:       c.GetBranch(),
		Status:       openapi.CopyResponseStatus(c.GetStatus()),
		RegisteredAt: c.GetRegisteredAt().AsTime().UTC(),
		UpdatedAt:    c.GetUpdatedAt().AsTime().UTC(),
		Version:      c.GetVersion(),
	}
	if c.CurrentLoanId != nil {
		r.CurrentLoanID = openapi.NewOptNilUUID(mustParseUUID(*c.CurrentLoanId))
	} else {
		r.CurrentLoanID.SetToNull()
	}
	if c.Reason != nil {
		r.Reason = openapi.NewOptNilString(*c.Reason)
	} else {
		r.Reason.SetToNull()
	}
	return r
}
