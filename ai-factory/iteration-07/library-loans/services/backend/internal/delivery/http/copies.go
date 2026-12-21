package http

import (
	"encoding/json"
	"net/http"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	"eventsalsa.dev/cqrs/query"

	commandsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type registerCopyRequest struct {
	CopyID string `json:"copy_id"`
	ISBN   string `json:"isbn"`
	Title  string `json:"title"`
}

type checkoutCopyRequest struct {
	LoanID        string `json:"loan_id"`
	PatronID      string `json:"patron_id"`
	ReservationID string `json:"reservation_id"`
	LoanDays      int    `json:"loan_days"`
}

type returnCopyRequest struct {
	LoanID   string `json:"loan_id"`
	PatronID string `json:"patron_id"`
}

func (h *Handler) registerCopy(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if principal.Role != RoleLibrarian {
		writeError(w, http.StatusForbidden, "librarian role required")
		return
	}
	var req registerCopyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd := commandsv1.RegisterCopy{
		CopyID:       req.CopyID,
		ISBN:         req.ISBN,
		Title:        req.Title,
		RegisteredAt: h.now(),
	}
	if err := h.commandBus.Dispatch(r.Context(), cmd); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) checkoutCopy(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if principal.Role != RolePatron {
		writeError(w, http.StatusForbidden, "patron role required")
		return
	}
	var req checkoutCopyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd := commandsv1.CheckoutCopy{
		CopyID:        r.PathValue("copyID"),
		LoanID:        req.LoanID,
		PatronID:      req.PatronID,
		ReservationID: req.ReservationID,
		LoanDays:      req.LoanDays,
		CheckedOutAt:  h.now(),
	}
	if err := h.commandBus.Dispatch(r.Context(), cmd); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) returnCopy(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if principal.Role != RolePatron {
		writeError(w, http.StatusForbidden, "patron role required")
		return
	}
	var req returnCopyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd := commandsv1.ReturnCopy{
		CopyID:     r.PathValue("copyID"),
		LoanID:     req.LoanID,
		PatronID:   req.PatronID,
		ReturnedAt: h.now(),
	}
	if err := h.commandBus.Dispatch(r.Context(), cmd); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) getCopy(w http.ResponseWriter, r *http.Request) {
	entry, err := query.Execute[*queriesv1.CopyCatalogEntry](r.Context(), h.queryBus, queriesv1.GetCopy{
		CopyID: r.PathValue("copyID"),
	})
	if err != nil {
		mapError(w, err)
		return
	}
	payload, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(entry)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func (h *Handler) now() string {
	return h.clock().UTC().Format(time.RFC3339Nano)
}
