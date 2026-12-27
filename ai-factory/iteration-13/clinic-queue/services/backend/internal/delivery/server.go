package delivery

import (
	"encoding/json"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

// ReadinessCheck reports whether the server's dependencies and background daemons are ready.
type ReadinessCheck func() bool

// NewMux builds the root HTTP mux with public /healthz and /readyz probes and authenticated OpenAPI routes.
func NewMux(
	cmdBus *command.Bus,
	queryBus *query.Bus,
	verifier *auth.Verifier,
	ready ReadinessCheck,
) (*http.ServeMux, error) {
	oasServer, err := openapi.NewServer(
		NewAPIHandler(cmdBus, queryBus),
		NewSecurityHandler(verifier),
		openapi.WithErrorHandler(ErrorHandler),
	)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", writeOK)
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if ready != nil && !ready() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(healthResponse{Status: "not_ready"})
			return
		}
		writeOK(w, nil)
	})
	mux.Handle("/", oasServer)
	return mux, nil
}
