package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	consultationpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

func (s *Server) scheduleFollowUp(w http.ResponseWriter, r *http.Request) {
	cmd := &consultationpublic.ScheduleFollowUp{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeConsultationError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (s *Server) cancelFollowUp(w http.ResponseWriter, r *http.Request) {
	cmd := &consultationpublic.CancelFollowUp{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.FollowUpId = r.PathValue("id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeConsultationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getFollowUp(w http.ResponseWriter, r *http.Request) {
	req := &consultationpublic.GetFollowUp{FollowUpId: r.PathValue("id")}
	resp, err := query.Execute[*consultationpublic.FollowUpView](r.Context(), s.queryBus, req)
	if err != nil {
		writeConsultationError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}
