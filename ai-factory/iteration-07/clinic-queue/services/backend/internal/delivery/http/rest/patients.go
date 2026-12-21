package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	receptionpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func (s *Server) registerPatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.RegisterPatient{}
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

func (s *Server) updatePatientContact(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.UpdatePatientContact{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.PatientId = r.PathValue("patient_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeReceptionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) erasePatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptionpublic.ErasePatient{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.PatientId = r.PathValue("patient_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeReceptionError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getPatient(w http.ResponseWriter, r *http.Request) {
	req := &receptionpublic.GetPatientRequest{PatientId: r.PathValue("patient_id")}
	resp, err := query.Execute[*receptionpublic.GetPatientResponse](r.Context(), s.queryBus, req)
	if err != nil {
		writeReceptionError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}
