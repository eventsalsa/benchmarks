package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	receptionpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func (s *Server) checkInPatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.CheckInPatient{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeReceptionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) callNextPatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.CallNextPatient{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.EntryId = r.PathValue("entry_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeReceptionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) cancelQueueEntry(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.CancelQueueEntry{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.EntryId = r.PathValue("entry_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeReceptionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) markNoShow(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.MarkNoShow{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.EntryId = r.PathValue("entry_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeReceptionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listQueueEntries(w http.ResponseWriter, r *http.Request) {
	req := &receptionpublic.ListQueueEntriesRequest{PatientId: queryParam(r, "patient_id")}
	resp, err := query.Execute[*receptionpublic.ListQueueEntriesResponse](r.Context(), s.queryBus, req)
	if err != nil {
		writeReceptionError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}
