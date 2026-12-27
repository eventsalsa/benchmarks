package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func (h *Handler) RegisterPatron(ctx context.Context, req *openapi.RegisterPatronRequest) (openapi.RegisterPatronRes, error) {
	id := uuid.New().String()
	if req.PatronID.Set {
		id = req.PatronID.Value.String()
	}
	cmd := &cmdv1.RegisterPatron{
		PatronId:     id,
		FullName:     req.FullName,
		Email:        req.Email,
		RegisteredAt: timestamppb.New(time.Now().UTC()),
	}
	if req.Phone.Set {
		v := req.Phone.Value
		cmd.Phone = &v
	}
	if req.Address.Set {
		v := req.Address.Value
		cmd.Address = &v
	}
	if err := h.patronsCmd.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrInvalidRequest):
				return &openapi.RegisterPatronBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, patronspub.ErrConflict):
				return &openapi.RegisterPatronConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIPatron(profile), nil
}

func (h *Handler) ListPatrons(ctx context.Context, params openapi.ListPatronsParams) (openapi.ListPatronsRes, error) {
	resp, err := query.Execute[*qryv1.ListPatronsResponse](ctx, h.patronsQry, &qryv1.ListPatrons{
		Limit:  clampInt32(params.Limit.Or(50)),
		Offset: clampInt32(params.Offset.Or(0)),
	})
	if err != nil {
		if errors.Is(err, patronspub.ErrInvalidRequest) {
			return &openapi.ListPatronsBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
		}
		return nil, err
	}
	out := make([]openapi.PatronResponse, 0, len(resp.GetPatrons()))
	for _, p := range resp.GetPatrons() {
		out = append(out, *toOAPIPatron(p))
	}
	return &openapi.ListPatronsResponse{Patrons: out, Total: int(resp.GetTotal())}, nil
}

func (h *Handler) GetPatron(ctx context.Context, params openapi.GetPatronParams) (openapi.GetPatronRes, error) {
	id := params.PatronID.String()
	if !requireSelfOrStaff(ctx, id) {
		return &openapi.GetPatronForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		switch {
		case errors.Is(err, patronspub.ErrInvalidRequest):
			return &openapi.GetPatronBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
		case errors.Is(err, patronspub.ErrNotFound):
			return &openapi.GetPatronNotFound{Error: errDetail("not_found", "resource not found")}, nil
		default:
			return nil, err
		}
	}
	return toOAPIPatron(profile), nil
}

func (h *Handler) UpdatePatronContact(ctx context.Context, req *openapi.UpdatePatronContactRequest, params openapi.UpdatePatronContactParams) (openapi.UpdatePatronContactRes, error) {
	id := params.PatronID.String()
	cmd := &cmdv1.UpdatePatronContact{
		PatronId:  id,
		FullName:  req.FullName,
		Email:     req.Email,
		UpdatedAt: timestamppb.New(time.Now().UTC()),
	}
	if req.Phone.Set {
		v := req.Phone.Value
		cmd.Phone = &v
	}
	if req.Address.Set {
		v := req.Address.Value
		cmd.Address = &v
	}
	if err := h.patronsCmd.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrInvalidRequest):
				return &openapi.UpdatePatronContactBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, patronspub.ErrNotFound):
				return &openapi.UpdatePatronContactNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, patronspub.ErrConflict):
				return &openapi.UpdatePatronContactConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIPatron(profile), nil
}

func (h *Handler) SuspendPatron(ctx context.Context, req *openapi.SuspendPatronRequest, params openapi.SuspendPatronParams) (openapi.SuspendPatronRes, error) {
	id := params.PatronID.String()
	err := h.patronsCmd.Dispatch(ctx, &cmdv1.SuspendPatron{
		PatronId:    id,
		Reason:      req.Reason,
		SuspendedAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrInvalidRequest):
				return &openapi.SuspendPatronBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, patronspub.ErrNotFound):
				return &openapi.SuspendPatronNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, patronspub.ErrConflict):
				return &openapi.SuspendPatronConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIPatron(profile), nil
}

func (h *Handler) ReinstatePatron(ctx context.Context, params openapi.ReinstatePatronParams) (openapi.ReinstatePatronRes, error) {
	id := params.PatronID.String()
	err := h.patronsCmd.Dispatch(ctx, &cmdv1.ReinstatePatron{
		PatronId:     id,
		ReinstatedAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrInvalidRequest):
				return &openapi.ReinstatePatronBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, patronspub.ErrNotFound):
				return &openapi.ReinstatePatronNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, patronspub.ErrConflict):
				return &openapi.ReinstatePatronConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIPatron(profile), nil
}

func (h *Handler) OverrideSuspension(ctx context.Context, req *openapi.OverrideSuspensionRequest, params openapi.OverrideSuspensionParams) (openapi.OverrideSuspensionRes, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok || principal.Sub == "" {
		return &openapi.OverrideSuspensionUnauthorized{Error: errDetail("unauthenticated", "authentication required")}, nil
	}
	id := params.PatronID.String()
	err := h.patronsCmd.Dispatch(ctx, &cmdv1.OverrideSuspension{
		PatronId:     id,
		Reason:       req.Reason,
		OverriddenBy: principal.Sub,
		OverriddenAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrInvalidRequest):
				return &openapi.OverrideSuspensionBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, patronspub.ErrNotFound):
				return &openapi.OverrideSuspensionNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, patronspub.ErrConflict):
				return &openapi.OverrideSuspensionConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIPatron(profile), nil
}

func (h *Handler) ErasePatronData(ctx context.Context, params openapi.ErasePatronDataParams) (openapi.ErasePatronDataRes, error) {
	id := params.PatronID.String()
	err := h.patronsCmd.Dispatch(ctx, &cmdv1.ErasePatronData{
		PatronId: id,
		ErasedAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrNotFound):
				return &openapi.ErasePatronDataNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, patronspub.ErrInvalidRequest):
				return &openapi.ErasePatronDataBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			}
		}
		return nil, err
	}
	profile, err := query.Execute[*qryv1.PatronProfile](ctx, h.patronsQry, &qryv1.GetPatron{PatronId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIPatron(profile), nil
}

func toOAPIPatron(p *qryv1.PatronProfile) *openapi.PatronResponse {
	r := &openapi.PatronResponse{
		PatronID:         mustParseUUID(p.GetPatronId()),
		FullName:         p.GetFullName(),
		Status:           openapi.PatronResponseStatus(p.GetStatus()),
		Email:            p.GetEmail(),
		SuspensionReason: openapi.NewOptString(p.GetSuspensionReason()),
		RegisteredAt:     p.GetRegisteredAt().AsTime().UTC(),
		UpdatedAt:        p.GetUpdatedAt().AsTime().UTC(),
		Version:          p.GetVersion(),
	}
	if p.Phone != nil {
		r.Phone = openapi.NewOptNilString(*p.Phone)
	} else {
		r.Phone.SetToNull()
	}
	if p.Address != nil {
		r.Address = openapi.NewOptNilString(*p.Address)
	} else {
		r.Address.SetToNull()
	}
	if p.LastOverrideReason != nil {
		r.LastOverrideReason = openapi.NewOptNilString(*p.LastOverrideReason)
	} else {
		r.LastOverrideReason.SetToNull()
	}
	if p.LastOverriddenBy != nil {
		r.LastOverriddenBy = openapi.NewOptNilString(*p.LastOverriddenBy)
	} else {
		r.LastOverriddenBy.SetToNull()
	}
	if p.GetLastOverriddenAt() != nil && p.GetLastOverriddenAt().IsValid() {
		r.LastOverriddenAt = openapi.NewOptNilDateTime(p.GetLastOverriddenAt().AsTime().UTC())
	} else {
		r.LastOverriddenAt.SetToNull()
	}
	return r
}

func mustParseUUID(raw string) uuid.UUID {
	u, err := uuid.Parse(raw)
	if err != nil {
		panic("invalid persisted uuid: " + err.Error())
	}
	return u
}
