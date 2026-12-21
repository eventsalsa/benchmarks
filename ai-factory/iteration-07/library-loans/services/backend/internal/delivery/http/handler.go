// Package http exposes the lending REST JSON delivery adapter.
package http

import (
	"net/http"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Handler holds the wired buses and clock used by the lending HTTP routes.
type Handler struct {
	commandBus *command.Bus
	queryBus   *query.Bus
	clock      func() time.Time
}

// NewHandler builds the authenticated REST HTTP handler.
func NewHandler(
	commandBus *command.Bus,
	queryBus *query.Bus,
	secret []byte,
	clock func() time.Time,
) http.Handler {
	h := &Handler{commandBus: commandBus, queryBus: queryBus, clock: clock}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/copies", h.registerCopy)
	mux.HandleFunc("POST /v1/copies/{copyID}/checkout", h.checkoutCopy)
	mux.HandleFunc("POST /v1/copies/{copyID}/return", h.returnCopy)
	mux.HandleFunc("POST /v1/copies/{copyID}/reservations", h.reserveCopy)
	mux.HandleFunc("DELETE /v1/copies/{copyID}/reservations/{reservationID}", h.cancelReservation)
	mux.HandleFunc("GET /v1/copies/{copyID}/reservations", h.getReservationQueue)
	mux.HandleFunc("GET /v1/copies/{copyID}", h.getCopy)
	mux.HandleFunc("GET /v1/patrons/{patronID}/late-fees", h.getPatronLateFees)
	return AuthMiddleware(secret, clock)(mux)
}
