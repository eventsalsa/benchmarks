package rest

import (
	"context"
	"net/http"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	qv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

func mapQueueEntry(v *qv1.QueueEntryView) gen.QueueEntryResponse {
	return gen.QueueEntryResponse{
		EntryID:            v.GetEntryId(),
		PatientID:          v.GetPatientId(),
		TicketNumber:       v.GetTicketNumber(),
		Status:             v.GetStatus(),
		Room:               v.GetRoom(),
		ReasonForVisit:     v.GetReasonForVisit(),
		CancellationReason: optString(v.GetCancellationReason()),
		CheckedInAt:        fmtTS(v.GetCheckedInAt()),
		CalledAt:           optString(fmtTS(v.GetCalledAt())),
		CancelledAt:        optString(fmtTS(v.GetCancelledAt())),
		NoShowAt:           optString(fmtTS(v.GetNoShowAt())),
		CompletedAt:        optString(fmtTS(v.GetCompletedAt())),
	}
}

// CheckInPatient checks a patient into the queue (Receptionist).
func (s *Server) CheckInPatient(ctx context.Context, req *gen.CheckInPatientRequest) (gen.CheckInPatientRes, error) {
	eid := uuid.New().String()
	reason := ""
	if req.ReasonForVisit.Set {
		reason = req.ReasonForVisit.Value
	}
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.CheckInPatient{
		EntryId:        eid,
		PatientId:      req.PatientID,
		ReasonForVisit: reason,
		CheckedInAt:    timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.QueueEntryView](ctx, s.receptionQuery, &qv1.GetQueueEntry{EntryId: eid})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapQueueEntry(view)
	return &resp, nil
}

// CallNextPatient calls the oldest waiting entry into the given room (Receptionist).
func (s *Server) CallNextPatient(ctx context.Context, req *gen.CallNextPatientRequest) (gen.CallNextPatientRes, error) {
	list, err := query.Execute[*qv1.QueueEntryListView](ctx, s.receptionQuery, &qv1.ListQueueEntries{Status: "waiting"})
	if err != nil {
		return mapDomainError(err), nil
	}
	if len(list.GetEntries()) == 0 {
		return errRes(http.StatusConflict, "no waiting patients in queue"), nil
	}
	nextID := list.GetEntries()[0].GetEntryId()
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.CallNextPatient{
		EntryId:  nextID,
		Room:     req.Room,
		CalledAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.QueueEntryView](ctx, s.receptionQuery, &qv1.GetQueueEntry{EntryId: nextID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapQueueEntry(view)
	return &resp, nil
}

// ListQueueEntries lists queue entries optionally filtered by status (Receptionist).
func (s *Server) ListQueueEntries(ctx context.Context, params gen.ListQueueEntriesParams) (gen.ListQueueEntriesRes, error) {
	status := ""
	if params.Status.Set {
		status = params.Status.Value
	}
	list, err := query.Execute[*qv1.QueueEntryListView](ctx, s.receptionQuery, &qv1.ListQueueEntries{Status: status})
	if err != nil {
		return mapDomainError(err), nil
	}
	entries := make([]gen.QueueEntryResponse, 0, len(list.GetEntries()))
	for _, e := range list.GetEntries() {
		entries = append(entries, mapQueueEntry(e))
	}
	return &gen.QueueEntryListResponse{Entries: entries}, nil
}

// GetQueueEntry retrieves a queue entry by ID (Receptionist).
func (s *Server) GetQueueEntry(ctx context.Context, params gen.GetQueueEntryParams) (gen.GetQueueEntryRes, error) {
	view, err := query.Execute[*qv1.QueueEntryView](ctx, s.receptionQuery, &qv1.GetQueueEntry{EntryId: params.EntryID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapQueueEntry(view)
	return &resp, nil
}

// CancelQueueEntry cancels a waiting or called queue entry (Receptionist).
func (s *Server) CancelQueueEntry(ctx context.Context, req *gen.CancelQueueEntryRequest, params gen.CancelQueueEntryParams) (gen.CancelQueueEntryRes, error) {
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.CancelQueueEntry{
		EntryId:     params.EntryID,
		Reason:      req.Reason,
		CancelledAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.QueueEntryView](ctx, s.receptionQuery, &qv1.GetQueueEntry{EntryId: params.EntryID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapQueueEntry(view)
	return &resp, nil
}

// MarkNoShow marks a called queue entry as no-show (Receptionist).
func (s *Server) MarkNoShow(ctx context.Context, params gen.MarkNoShowParams) (gen.MarkNoShowRes, error) {
	if err := s.receptionCmd.Dispatch(ctx, &cmdv1.MarkNoShow{
		EntryId:  params.EntryID,
		MarkedAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.QueueEntryView](ctx, s.receptionQuery, &qv1.GetQueueEntry{EntryId: params.EntryID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapQueueEntry(view)
	return &resp, nil
}
