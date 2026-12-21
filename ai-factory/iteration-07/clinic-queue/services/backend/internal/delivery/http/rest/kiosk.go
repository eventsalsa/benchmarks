package rest

import (
	"net/http"

	receptionpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func (s *Server) issueKioskToken(w http.ResponseWriter, r *http.Request) {
	req := &receptionpublic.IssueKioskTokenRequest{}
	if err := decodeProtoRequest(r, req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	resp, err := s.kiosk.Issue(r.Context(), req)
	if err != nil {
		writeReceptionError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func (s *Server) rotateKioskToken(w http.ResponseWriter, r *http.Request) {
	req := &receptionpublic.RotateKioskTokenRequest{KioskId: r.PathValue("kiosk_id")}
	if err := decodeProtoRequest(r, req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	req.KioskId = r.PathValue("kiosk_id")
	resp, err := s.kiosk.Rotate(r.Context(), req)
	if err != nil {
		writeReceptionError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func (s *Server) getKioskToken(w http.ResponseWriter, r *http.Request) {
	req := &receptionpublic.GetKioskTokenRequest{KioskId: r.PathValue("kiosk_id")}
	resp, err := s.kiosk.Get(r.Context(), req)
	if err != nil {
		writeReceptionError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func (s *Server) revokeKioskToken(w http.ResponseWriter, r *http.Request) {
	req := &receptionpublic.RevokeKioskTokenRequest{KioskId: r.PathValue("kiosk_id")}
	resp, err := s.kiosk.Revoke(r.Context(), req)
	if err != nil {
		writeReceptionError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}
