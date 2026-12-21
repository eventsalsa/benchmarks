package rest

import (
	"encoding/json"
	"net/http"

	"eventsalsa.dev/cqrs/query"

	consultationpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

func (s *Server) startConsultation(w http.ResponseWriter, r *http.Request) {
	cmd := &consultationpublic.StartConsultation{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.ConsultationId = r.PathValue("consultation_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeConsultationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) recordClinicalNote(w http.ResponseWriter, r *http.Request) {
	cmd := &consultationpublic.RecordClinicalNote{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.ConsultationId = r.PathValue("consultation_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeConsultationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) completeConsultation(w http.ResponseWriter, r *http.Request) {
	cmd := &consultationpublic.CompleteConsultation{}
	if err := decodeProtoRequest(r, cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cmd.ConsultationId = r.PathValue("consultation_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeConsultationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getConsultation(w http.ResponseWriter, r *http.Request) {
	req := &consultationpublic.GetConsultationRequest{ConsultationId: r.PathValue("consultation_id")}
	resp, err := query.Execute[*consultationpublic.GetConsultationResponse](r.Context(), s.queryBus, req)
	if err != nil {
		writeConsultationError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func (s *Server) listConsultations(w http.ResponseWriter, r *http.Request) {
	req := &consultationpublic.ListConsultationsRequest{PatientId: queryParam(r, "patient_id")}
	resp, err := query.Execute[*consultationpublic.ListConsultationsResponse](r.Context(), s.queryBus, req)
	if err != nil {
		writeConsultationError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

type rotateBillingResponse struct {
	ConsultationID string `json:"consultation_id"`
	KeyVersion     int32  `json:"key_version"`
}

func (s *Server) rotateBillingKey(w http.ResponseWriter, r *http.Request) {
	consultationID := r.PathValue("consultation_id")
	keyVersion, err := s.billingKeys.Rotate(r.Context(), consultationID)
	if err != nil {
		writeConsultationError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(rotateBillingResponse{
		ConsultationID: consultationID,
		KeyVersion:     keyVersion,
	})
}
