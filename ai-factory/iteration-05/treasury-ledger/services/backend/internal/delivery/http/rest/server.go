package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

type Server struct {
	mux        *http.ServeMux
	commandBus *command.Bus
	queryBus   *query.Bus
}

func NewServer(commandBus *command.Bus, queryBus *query.Bus) *Server {
	server := &Server{
		mux:        http.NewServeMux(),
		commandBus: commandBus,
		queryBus:   queryBus,
	}
	server.registerExpenseRoutes()
	server.registerReimbursementRoutes()
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Handler() http.Handler {
	return s.mux
}
