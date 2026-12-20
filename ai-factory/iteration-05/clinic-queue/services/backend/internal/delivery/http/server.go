package http

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

type Server struct {
	commandBus *command.Bus
	queryBus   *query.Bus
	mux        *http.ServeMux
}

func NewServer(commandBus *command.Bus, queryBus *query.Bus) *Server {
	server := &Server{
		commandBus: commandBus,
		queryBus:   queryBus,
		mux:        http.NewServeMux(),
	}
	server.registerRoutes()
	return server
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /triage/tickets", requireRoles(s.checkInPatient, RoleReceptionist))
	s.mux.HandleFunc("POST /triage/tickets/{ticket_id}/assess", requireRoles(s.assessTriage, RoleNurse))
	s.mux.HandleFunc("POST /triage/tickets/{ticket_id}/erase-contact", requireRoles(s.erasePatientContact, RoleReceptionist))
	s.mux.HandleFunc("GET /triage/tickets/{ticket_id}", requireRoles(s.getTriageTicket, RoleReceptionist, RoleNurse, RolePhysician))
	s.mux.HandleFunc("GET /triage/queue", requireRoles(s.listTriageQueue, RoleReceptionist, RoleNurse, RolePhysician))

	s.mux.HandleFunc("POST /consultations/{consultation_id}/hand-over", requireRoles(s.handOverConsultation, RolePhysician))
	s.mux.HandleFunc("POST /consultations/{consultation_id}/complete", requireRoles(s.completeConsultation, RolePhysician))
	s.mux.HandleFunc("GET /consultations/{consultation_id}", requireRoles(s.getConsultation, RoleNurse, RolePhysician))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}
