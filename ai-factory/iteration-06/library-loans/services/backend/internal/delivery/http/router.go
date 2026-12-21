package httpdelivery

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

func NewRouter(commandBus *command.Bus, queryBus *query.Bus, cfg Config) http.Handler {
	copies := NewCopiesHandler(commandBus, queryBus)
	lateFees := NewLateFeesHandler(queryBus)
	reservations := NewReservationsHandler(commandBus, queryBus)
	auth := &authenticator{bearerToken: cfg.BearerToken}

	mux := http.NewServeMux()
	mux.Handle("POST /v1/copies", auth.protect(RoleLibrarian)(http.HandlerFunc(copies.RegisterCopy)))
	mux.Handle("POST /v1/copies/{copyID}/checkout", auth.protect(RolePatron)(http.HandlerFunc(copies.CheckoutCopy)))
	mux.Handle("POST /v1/copies/{copyID}/return", auth.protect(RolePatron)(http.HandlerFunc(copies.ReturnCopy)))
	mux.Handle("POST /v1/copies/{copyID}/reservations", auth.protect(RolePatron)(http.HandlerFunc(reservations.ReserveCopy)))
	mux.Handle("DELETE /v1/copies/{copyID}/reservations/{reservationID}", auth.protect(RolePatron)(http.HandlerFunc(reservations.CancelReservation)))
	mux.Handle("GET /v1/copies", auth.protect(RoleLibrarian, RolePatron)(http.HandlerFunc(copies.ListCopies)))
	mux.Handle("GET /v1/copies/{copyID}", auth.protect(RoleLibrarian, RolePatron)(http.HandlerFunc(copies.GetCopy)))
	mux.Handle("GET /v1/late-fees", auth.protect(RoleLibrarian, RolePatron)(http.HandlerFunc(lateFees.ListLateFees)))
	mux.Handle("GET /v1/late-fees/{loanID}", auth.protect(RoleLibrarian, RolePatron)(http.HandlerFunc(lateFees.GetLateFee)))
	mux.Handle("GET /v1/reservations", auth.protect(RoleLibrarian, RolePatron)(http.HandlerFunc(reservations.ListReservations)))
	mux.Handle("GET /v1/reservations/{reservationID}", auth.protect(RoleLibrarian, RolePatron)(http.HandlerFunc(reservations.GetReservation)))
	return mux
}
