package bootstrap

import (
	"net/http"

	deliveryhttp "clinicqueue.dev/backend/internal/delivery/http"
	consultationhttp "clinicqueue.dev/backend/internal/delivery/http/consultation"
	consogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
	receptionhttp "clinicqueue.dev/backend/internal/delivery/http/reception"
	recogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

func newHTTPHandler(cfg Config, buses *busSet) (http.Handler, error) {
	tokens := make(map[string]shared.Role, len(cfg.StaffTokens))
	for rawToken, role := range cfg.StaffTokens {
		tokens[shared.HashStaffToken(rawToken)] = role
	}
	receptionHandler := receptionhttp.NewHandler(buses.receptionCommands, buses.receptionQueries, cfg.KioskHMACKey)
	receptionServer, err := recogen.NewServer(receptionHandler, receptionhttp.NewSecurityHandler(tokens), recogen.WithErrorHandler(receptionhttp.ErrorHandler))
	if err != nil {
		return nil, err
	}
	consultationHandler := consultationhttp.NewHandler(buses.consultationCommands, buses.consultationQueries)
	consultationServer, err := consogen.NewServer(consultationHandler, consultationhttp.NewSecurityHandler(tokens), consogen.WithErrorHandler(consultationhttp.ErrorHandler))
	if err != nil {
		return nil, err
	}
	receptionHTTP := receptionhttp.NewKioskACLMiddleware(buses.receptionQueries, cfg.KioskHMACKey)(receptionServer)
	return deliveryhttp.NewMux(receptionHTTP, consultationServer), nil
}
