package http

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Middleware is an outer HTTP handler decorator (used by tests for flow headers).
type Middleware func(http.Handler) http.Handler

// RouterConfig wires public buses and edge authentication into an HTTP handler.
type RouterConfig struct {
	CommandBus  *command.Bus
	QueryBus    *query.Bus
	Auth        AuthConfig
	Middlewares []Middleware
}

// NewRouter builds the clinic-queue HTTP router.
func NewRouter(cfg RouterConfig) http.Handler {
	if cfg.CommandBus == nil || cfg.QueryBus == nil {
		panic("delivery http: command and query buses are required")
	}
	reception := NewReceptionHandler(cfg.CommandBus, cfg.QueryBus)
	kiosk := NewKioskHandler(cfg.CommandBus, cfg.QueryBus)
	consultation := NewConsultationHandler(cfg.CommandBus, cfg.QueryBus)

	mux := http.NewServeMux()
	mux.Handle("POST /v1/reception/patients",
		cfg.Auth.RequireRole(RoleReceptionist, http.HandlerFunc(reception.RegisterPatient)))
	mux.Handle("POST /v1/reception/check-ins",
		cfg.Auth.RequireRole(RoleReceptionist, http.HandlerFunc(reception.CheckInPatient)))
	mux.Handle("POST /v1/reception/queue/next",
		cfg.Auth.RequireRole(RoleReceptionist, http.HandlerFunc(reception.CallNextPatient)))
	mux.Handle("POST /v1/reception/patients/{patient_id}/erase",
		cfg.Auth.RequireRole(RolePrivacyOfficer, http.HandlerFunc(reception.ErasePatient)))
	mux.Handle("GET /v1/reception/patients",
		cfg.Auth.RequireAuthenticated(http.HandlerFunc(reception.FindPatient)))
	mux.Handle("GET /v1/reception/patients/{patient_id}",
		cfg.Auth.RequireAuthenticated(http.HandlerFunc(reception.GetPatientByID)))
	mux.Handle("POST /v1/reception/kiosks/{kiosk_id}/token",
		cfg.Auth.RequireRole(RoleReceptionist, http.HandlerFunc(kiosk.IssueKioskToken)))
	mux.Handle("POST /v1/reception/kiosks/{kiosk_id}/revoke",
		cfg.Auth.RequireRole(RoleReceptionist, http.HandlerFunc(kiosk.RevokeKioskToken)))
	mux.Handle("GET /v1/reception/kiosks/{kiosk_id}",
		cfg.Auth.RequireAuthenticated(http.HandlerFunc(kiosk.GetKioskSession)))
	mux.Handle("GET /v1/reception/clinics/{clinic_id}/queue",
		cfg.Auth.RequireAuthenticated(http.HandlerFunc(reception.GetClinicQueue)))

	mux.Handle("POST /v1/consultations/{consultation_id}/notes",
		cfg.Auth.RequireRole(RoleClinician, http.HandlerFunc(consultation.RecordClinicalNotes)))
	mux.Handle("GET /v1/consultations/{consultation_id}",
		cfg.Auth.RequireAuthenticated(http.HandlerFunc(consultation.GetConsultation)))

	var handler http.Handler = mux
	for i := len(cfg.Middlewares) - 1; i >= 0; i-- {
		if cfg.Middlewares[i] != nil {
			handler = cfg.Middlewares[i](handler)
		}
	}
	return handler
}
