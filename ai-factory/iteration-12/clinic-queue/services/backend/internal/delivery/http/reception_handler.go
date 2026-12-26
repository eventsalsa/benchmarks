package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	reccmd "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	recqry "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/oas"
)

func (h *Handler) RegisterPatient(ctx context.Context, req *oas.RegisterPatientRequest) (*oas.PatientResponse, error) {
	now := time.Now().UTC()
	cmd := &reccmd.RegisterPatient{
		PatientId:    req.PatientID.String(),
		FullName:     req.FullName,
		RegisteredAt: timestamppb.New(now),
	}
	if req.Email.Set {
		e := req.Email.Value
		cmd.Email = &e
	}
	if req.Phone.Set {
		p := req.Phone.Value
		cmd.Phone = &p
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	h.logger.Info("patient registered", "patient_id", req.PatientID.String())
	return h.GetPatient(ctx, oas.GetPatientParams{PatientID: req.PatientID})
}

func (h *Handler) GetPatient(ctx context.Context, params oas.GetPatientParams) (*oas.PatientResponse, error) {
	view, err := query.Execute[*recqry.PatientView](ctx, h.qryBus, &recqry.GetPatient{
		PatientId: params.PatientID.String(),
	})
	if err != nil {
		return nil, err
	}
	return toPatientResponse(view), nil
}

func (h *Handler) ErasePatientPersonalData(ctx context.Context, params oas.ErasePatientPersonalDataParams) error {
	if err := h.cmdBus.Dispatch(ctx, &reccmd.ErasePatientPersonalData{
		PatientId: params.PatientID.String(),
		ErasedAt:  timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("patient personal data erased", "patient_id", params.PatientID.String())
	return nil
}

func (h *Handler) GetQueueBoard(ctx context.Context, params oas.GetQueueBoardParams) (*oas.QueueBoardResponse, error) {
	view, err := query.Execute[*recqry.QueueBoardView](ctx, h.qryBus, &recqry.GetQueueBoard{
		QueueDate: params.QueueDate,
	})
	if err != nil {
		return nil, err
	}
	return toQueueBoardResponse(view), nil
}

func (h *Handler) GetClinicianQueue(ctx context.Context, params oas.GetClinicianQueueParams) (*oas.ClinicianQueueResponse, error) {
	view, err := query.Execute[*recqry.ClinicianQueueView](ctx, h.qryBus, &recqry.GetClinicianQueue{
		QueueDate: params.QueueDate,
	})
	if err != nil {
		return nil, err
	}
	return toClinicianQueueResponse(view), nil
}

func (h *Handler) CheckInPatient(ctx context.Context, req *oas.CheckInPatientRequest, params oas.CheckInPatientParams) (*oas.QueueBoardResponse, error) {
	cmd := &reccmd.CheckInPatient{
		QueueDate:   params.QueueDate,
		TicketId:    req.TicketID.String(),
		PatientId:   req.PatientID.String(),
		CheckedInAt: timestamppb.New(time.Now().UTC()),
	}
	if req.Priority.Set {
		p := req.Priority.Value
		cmd.Priority = &p
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	h.logger.Info("patient checked in", "ticket_id", req.TicketID.String(), "patient_id", req.PatientID.String())
	return h.GetQueueBoard(ctx, oas.GetQueueBoardParams(params))
}

func (h *Handler) CallNextPatient(ctx context.Context, params oas.CallNextPatientParams) (*oas.QueueBoardResponse, error) {
	if err := h.cmdBus.Dispatch(ctx, &reccmd.CallNextPatient{
		QueueDate: params.QueueDate,
		CalledAt:  timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return nil, err
	}
	h.logger.Info("next patient called", "queue_date", params.QueueDate)
	return h.GetQueueBoard(ctx, oas.GetQueueBoardParams(params))
}

func (h *Handler) CancelTicket(ctx context.Context, req *oas.CancelTicketRequest, params oas.CancelTicketParams) error {
	if err := h.cmdBus.Dispatch(ctx, &reccmd.CancelTicket{
		QueueDate:   params.QueueDate,
		TicketId:    params.TicketID.String(),
		Reason:      req.Reason,
		CancelledAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("ticket cancelled", "ticket_id", params.TicketID.String())
	return nil
}

func (h *Handler) RecordNoShow(ctx context.Context, params oas.RecordNoShowParams) error {
	if err := h.cmdBus.Dispatch(ctx, &reccmd.RecordNoShow{
		QueueDate:  params.QueueDate,
		TicketId:   params.TicketID.String(),
		RecordedAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("ticket no-show recorded", "ticket_id", params.TicketID.String())
	return nil
}

func (h *Handler) IssueKioskCredential(ctx context.Context, req *oas.IssueKioskCredentialRequest) (*oas.IssuedKioskCredentialResponse, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	plainToken := base64.RawURLEncoding.EncodeToString(tokenBytes)
	issuedAt := time.Now().UTC()
	expiresAt := req.ExpiresAt.UTC()

	if err := h.cmdBus.Dispatch(ctx, &reccmd.IssueKioskCredential{
		CredentialId: req.CredentialID.String(),
		PatientId:    req.PatientID.String(),
		Token:        plainToken,
		ExpiresAt:    timestamppb.New(expiresAt),
		IssuedAt:     timestamppb.New(issuedAt),
	}); err != nil {
		return nil, err
	}
	h.logger.Info("kiosk credential issued", "credential_id", req.CredentialID.String(), "patient_id", req.PatientID.String())
	return &oas.IssuedKioskCredentialResponse{
		CredentialID: req.CredentialID,
		PatientID:    req.PatientID,
		Token:        plainToken,
		ExpiresAt:    expiresAt,
		IssuedAt:     issuedAt,
	}, nil
}

func (h *Handler) GetKioskCredential(ctx context.Context, params oas.GetKioskCredentialParams) (*oas.KioskCredentialResponse, error) {
	view, err := query.Execute[*recqry.KioskCredentialView](ctx, h.qryBus, &recqry.GetKioskCredential{
		CredentialId: params.CredentialID.String(),
	})
	if err != nil {
		return nil, err
	}
	return toKioskCredentialResponse(view), nil
}

func (h *Handler) VerifyKioskCredential(ctx context.Context, req *oas.VerifyKioskCredentialRequest, params oas.VerifyKioskCredentialParams) error {
	if err := h.cmdBus.Dispatch(ctx, &reccmd.VerifyKioskCredential{
		CredentialId: params.CredentialID.String(),
		Token:        req.Token,
		VerifiedAt:   timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("kiosk credential verified", "credential_id", params.CredentialID.String())
	return nil
}

func (h *Handler) RevokeKioskCredential(ctx context.Context, params oas.RevokeKioskCredentialParams) error {
	if err := h.cmdBus.Dispatch(ctx, &reccmd.RevokeKioskCredential{
		CredentialId: params.CredentialID.String(),
		RevokedAt:    timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("kiosk credential revoked", "credential_id", params.CredentialID.String())
	return nil
}

func toPatientResponse(v *recqry.PatientView) *oas.PatientResponse {
	id, _ := uuid.Parse(v.GetPatientId())
	res := &oas.PatientResponse{
		PatientID:    id,
		FullName:     v.GetFullName(),
		Erased:       v.GetErased(),
		RegisteredAt: tsTime(v.GetRegisteredAt()),
	}
	if v.Email != nil {
		res.Email = oas.NewOptString(*v.Email)
	}
	if v.Phone != nil {
		res.Phone = oas.NewOptString(*v.Phone)
	}
	if v.GetErasedAt() != nil && v.GetErasedAt().IsValid() {
		res.ErasedAt = oas.NewOptDateTime(v.GetErasedAt().AsTime().UTC())
	}
	return res
}

func toQueueBoardResponse(v *recqry.QueueBoardView) *oas.QueueBoardResponse {
	tickets := make([]oas.QueueTicketResponse, 0, len(v.GetTickets()))
	for _, t := range v.GetTickets() {
		tid, _ := uuid.Parse(t.GetTicketId())
		pid, _ := uuid.Parse(t.GetPatientId())
		item := oas.QueueTicketResponse{
			TicketID:       tid,
			PatientID:      pid,
			SequenceNumber: t.GetSequenceNumber(),
			Priority:       t.GetPriority(),
			Status:         t.GetStatus(),
			Reason:         t.GetReason(),
		}
		if t.GetCheckedInAt() != nil && t.GetCheckedInAt().IsValid() {
			item.CheckedInAt = oas.NewOptDateTime(t.GetCheckedInAt().AsTime().UTC())
		}
		if t.GetCalledAt() != nil && t.GetCalledAt().IsValid() {
			item.CalledAt = oas.NewOptDateTime(t.GetCalledAt().AsTime().UTC())
		}
		if t.GetCancelledAt() != nil && t.GetCancelledAt().IsValid() {
			item.CancelledAt = oas.NewOptDateTime(t.GetCancelledAt().AsTime().UTC())
		}
		if t.GetNoShowAt() != nil && t.GetNoShowAt().IsValid() {
			item.NoShowAt = oas.NewOptDateTime(t.GetNoShowAt().AsTime().UTC())
		}
		tickets = append(tickets, item)
	}
	return &oas.QueueBoardResponse{
		QueueDate: v.GetQueueDate(),
		Tickets:   tickets,
	}
}

func toClinicianQueueResponse(v *recqry.ClinicianQueueView) *oas.ClinicianQueueResponse {
	entries := make([]oas.ClinicianQueueEntryResponse, 0, len(v.GetEntries()))
	for _, e := range v.GetEntries() {
		tid, _ := uuid.Parse(e.GetTicketId())
		pid, _ := uuid.Parse(e.GetPatientId())
		entries = append(entries, oas.ClinicianQueueEntryResponse{
			QueueDate:      e.GetQueueDate(),
			TicketID:       tid,
			PatientID:      pid,
			SequenceNumber: e.GetSequenceNumber(),
			Priority:       e.GetPriority(),
			CheckedInAt:    tsTime(e.GetCheckedInAt()),
		})
	}
	return &oas.ClinicianQueueResponse{
		QueueDate: v.GetQueueDate(),
		Entries:   entries,
	}
}

func toKioskCredentialResponse(v *recqry.KioskCredentialView) *oas.KioskCredentialResponse {
	cid, _ := uuid.Parse(v.GetCredentialId())
	pid, _ := uuid.Parse(v.GetPatientId())
	res := &oas.KioskCredentialResponse{
		CredentialID: cid,
		PatientID:    pid,
		Status:       v.GetStatus(),
		ExpiresAt:    tsTime(v.GetExpiresAt()),
		IssuedAt:     tsTime(v.GetIssuedAt()),
	}
	if v.GetVerifiedAt() != nil && v.GetVerifiedAt().IsValid() {
		res.VerifiedAt = oas.NewOptDateTime(v.GetVerifiedAt().AsTime().UTC())
	}
	if v.GetRevokedAt() != nil && v.GetRevokedAt().IsValid() {
		res.RevokedAt = oas.NewOptDateTime(v.GetRevokedAt().AsTime().UTC())
	}
	return res
}

func tsTime(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Time{}
}
