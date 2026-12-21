package httpdelivery

import (
	"encoding/json"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type ReservationsHandler struct {
	commands *command.Bus
	queries  *query.Bus
}

func NewReservationsHandler(commandsBus *command.Bus, queryBus *query.Bus) *ReservationsHandler {
	return &ReservationsHandler{commands: commandsBus, queries: queryBus}
}

func (h *ReservationsHandler) ReserveCopy(w http.ResponseWriter, r *http.Request) {
	var cmd commands.ReserveCopy
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd.CopyID = r.PathValue("copyID")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"status":         "reserved",
		"copy_id":        cmd.CopyID,
		"reservation_id": cmd.ReservationID,
	})
}

func (h *ReservationsHandler) CancelReservation(w http.ResponseWriter, r *http.Request) {
	var cmd commands.CancelReservation
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd.CopyID = r.PathValue("copyID")
	cmd.ReservationID = r.PathValue("reservationID")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":         "cancelled",
		"copy_id":        cmd.CopyID,
		"reservation_id": cmd.ReservationID,
	})
}

func (h *ReservationsHandler) ListReservations(w http.ResponseWriter, r *http.Request) {
	list, err := query.Execute[*queries.ReservationList](
		r.Context(),
		h.queries,
		queries.ListReservations{},
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, list)
}

func (h *ReservationsHandler) GetReservation(w http.ResponseWriter, r *http.Request) {
	view, err := query.Execute[*queries.ReservationView](
		r.Context(),
		h.queries,
		queries.GetReservation{ReservationID: r.PathValue("reservationID")},
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, view)
}
