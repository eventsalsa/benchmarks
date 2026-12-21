package rest

import (
	"context"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	receptionpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

// BillingKeyRotator rotates the consultation-scoped rotatable DEK.
type BillingKeyRotator interface {
	Rotate(ctx context.Context, consultationID string) (int32, error)
}

// Deps carries the public buses and services used by the REST delivery edge.
type Deps struct {
	CommandBus  *command.Bus
	QueryBus    *query.Bus
	Kiosk       receptionpublic.KioskTokenService
	BillingKeys BillingKeyRotator
	AuthSecret  []byte
}

// Server exposes the authenticated HTTP REST surface.
type Server struct {
	commandBus  *command.Bus
	queryBus    *query.Bus
	kiosk       receptionpublic.KioskTokenService
	billingKeys BillingKeyRotator
	authSecret  []byte
}

func NewServer(deps Deps) *Server {
	return &Server{
		commandBus:  deps.CommandBus,
		queryBus:    deps.QueryBus,
		kiosk:       deps.Kiosk,
		billingKeys: deps.BillingKeys,
		authSecret:  deps.AuthSecret,
	}
}

// Routes builds the authenticated HTTP mux.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("POST /v1/patients", s.requireRole(RoleReceptionist, s.registerPatient))
	mux.Handle("PATCH /v1/patients/{patient_id}/contact", s.requireRole(RoleReceptionist, s.updatePatientContact))
	mux.Handle("DELETE /v1/patients/{patient_id}", s.requireRole(RolePrivacyOfficer, s.erasePatient))
	mux.Handle("GET /v1/patients/{patient_id}", s.requireRole(RoleReceptionist, s.getPatient))

	mux.Handle("POST /v1/queue-entries", s.requireRole(RoleReceptionist, s.checkInPatient))
	mux.Handle("POST /v1/queue-entries/{entry_id}/call", s.requireRole(RoleReceptionist, s.callNextPatient))
	mux.Handle("POST /v1/queue-entries/{entry_id}/cancel", s.requireRole(RoleReceptionist, s.cancelQueueEntry))
	mux.Handle("POST /v1/queue-entries/{entry_id}/no-show", s.requireRole(RoleReceptionist, s.markNoShow))
	mux.Handle("GET /v1/queue-entries", s.requireRole(RoleReceptionist, s.listQueueEntries))

	mux.Handle("POST /v1/kiosk-tokens", s.requireRole(RoleReceptionist, s.issueKioskToken))
	mux.Handle("POST /v1/kiosk-tokens/{kiosk_id}/rotate", s.requireRole(RoleReceptionist, s.rotateKioskToken))
	mux.Handle("GET /v1/kiosk-tokens/{kiosk_id}", s.requireRole(RoleReceptionist, s.getKioskToken))
	mux.Handle("DELETE /v1/kiosk-tokens/{kiosk_id}", s.requireRole(RoleReceptionist, s.revokeKioskToken))

	mux.Handle("POST /v1/consultations/{consultation_id}/start", s.requireRole(RoleClinician, s.startConsultation))
	mux.Handle("POST /v1/consultations/{consultation_id}/notes", s.requireRole(RoleClinician, s.recordClinicalNote))
	mux.Handle("POST /v1/consultations/{consultation_id}/complete", s.requireRole(RoleClinician, s.completeConsultation))
	mux.Handle("GET /v1/consultations/{consultation_id}", s.requireRole(RoleClinician, s.getConsultation))
	mux.Handle("GET /v1/consultations", s.requireRole(RoleClinician, s.listConsultations))
	mux.Handle("POST /v1/consultation-billing/{consultation_id}/rotate", s.requireRole(RoleClinician, s.rotateBillingKey))

	mux.Handle("POST /v1/follow-ups", s.requireRole(RoleClinician, s.scheduleFollowUp))
	mux.Handle("POST /v1/follow-ups/{id}/cancel", s.requireRole(RoleClinician, s.cancelFollowUp))
	mux.Handle("GET /v1/follow-ups/{id}", s.requireRole(RoleClinician, s.getFollowUp))

	return mux
}
