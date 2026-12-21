package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"google.golang.org/protobuf/encoding/protojson"

	"eventsalsa.dev/cqrs/query"

	commandsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type reserveCopyRequest struct {
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
}

type cancelReservationRequest struct {
	PatronID string `json:"patron_id"`
}

func (h *Handler) reserveCopy(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if principal.Role != RolePatron {
		writeError(w, http.StatusForbidden, "patron role required")
		return
	}
	var req reserveCopyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	patronID := req.PatronID
	if patronID == "" {
		patronID = principal.Subject
	}
	cmd := commandsv1.ReserveCopy{
		CopyID:        r.PathValue("copyID"),
		ReservationID: req.ReservationID,
		PatronID:      patronID,
		PlacedAt:      h.now(),
	}
	if err := h.commandBus.Dispatch(r.Context(), cmd); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":         "ok",
		"reservation_id": cmd.ReservationID,
	})
}

func (h *Handler) cancelReservation(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if principal.Role != RolePatron {
		writeError(w, http.StatusForbidden, "patron role required")
		return
	}
	var req cancelReservationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	patronID := req.PatronID
	if patronID == "" {
		patronID = principal.Subject
	}
	cmd := commandsv1.CancelReservation{
		CopyID:        r.PathValue("copyID"),
		ReservationID: r.PathValue("reservationID"),
		PatronID:      patronID,
		CancelledAt:   h.now(),
	}
	if err := h.commandBus.Dispatch(r.Context(), cmd); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) getReservationQueue(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if principal.Role != RoleLibrarian && principal.Role != RolePatron {
		writeError(w, http.StatusForbidden, "librarian or patron role required")
		return
	}
	view, err := query.Execute[*queriesv1.ReservationQueueView](r.Context(), h.queryBus, queriesv1.GetReservationQueue{
		CopyID: r.PathValue("copyID"),
	})
	if err != nil {
		mapError(w, err)
		return
	}
	payload, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(view)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}
