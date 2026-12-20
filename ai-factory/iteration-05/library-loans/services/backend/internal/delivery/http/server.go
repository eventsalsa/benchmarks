package http

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Server exposes lending HTTP routes over wired command and query buses.
type Server struct {
	commands *command.Bus
	queries  *query.Bus
	handler  http.Handler
}

// NewServer constructs the HTTP server handlers and mounts routes with edge auth.
func NewServer(commands *command.Bus, queries *query.Bus) *Server {
	server := &Server{
		commands: commands,
		queries:  queries,
	}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/copies", withActorRole(http.HandlerFunc(server.catalogCopy), roleLibrarian))
	mux.Handle("POST /v1/copies/{copyId}/checkout", withActorRole(http.HandlerFunc(server.checkoutCopy), rolePatron))
	mux.Handle("POST /v1/copies/{copyId}/return", withActorRole(http.HandlerFunc(server.returnCopy), rolePatron))
	mux.Handle("POST /v1/copies/{copyId}/clear-damage", withActorRole(http.HandlerFunc(server.clearDamagedCopy), roleLibrarian))
	mux.Handle("GET /v1/copies", withActorRole(http.HandlerFunc(server.listCopies), roleLibrarian, rolePatron))
	mux.Handle("GET /v1/copies/{copyId}", withActorRole(http.HandlerFunc(server.getCopy), roleLibrarian, rolePatron))
	server.handler = mux
	return server
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s
}
