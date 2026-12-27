package delivery

import (
	"context"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

// ReadinessChecker checks downstream dependencies for GET /readyz.
type ReadinessChecker func(ctx context.Context) error

// Handler implements the generated ogen openapi.Handler interface by delegating
// strictly to per-BC command and query buses.
type Handler struct {
	patronsCmd *command.Bus
	patronsQry *query.Bus
	catalogCmd *command.Bus
	catalogQry *query.Bus
	loansCmd   *command.Bus
	loansQry   *query.Bus
	finesCmd   *command.Bus
	finesQry   *query.Bus
	auditQry   *query.Bus
	readyCheck ReadinessChecker
}

var _ openapi.Handler = (*Handler)(nil)

// Deps bundles the wired CQRS buses and readiness checker injected from bootstrap.
type Deps struct {
	PatronsCmd *command.Bus
	PatronsQry *query.Bus
	CatalogCmd *command.Bus
	CatalogQry *query.Bus
	LoansCmd   *command.Bus
	LoansQry   *query.Bus
	FinesCmd   *command.Bus
	FinesQry   *query.Bus
	AuditQry   *query.Bus
	ReadyCheck ReadinessChecker
}

// NewHandler constructs the REST API handler.
func NewHandler(d Deps) *Handler {
	return &Handler{
		patronsCmd: d.PatronsCmd,
		patronsQry: d.PatronsQry,
		catalogCmd: d.CatalogCmd,
		catalogQry: d.CatalogQry,
		loansCmd:   d.LoansCmd,
		loansQry:   d.LoansQry,
		finesCmd:   d.FinesCmd,
		finesQry:   d.FinesQry,
		auditQry:   d.AuditQry,
		readyCheck: d.ReadyCheck,
	}
}

// NewServer constructs the configured ogen http.Handler with fail-closed auth and opaque error mapping.
func NewServer(h *Handler, signingKey []byte) (http.Handler, error) {
	sec, err := NewJWTSecurityHandler(signingKey)
	if err != nil {
		return nil, err
	}
	return openapi.NewServer(
		h,
		sec,
		openapi.WithErrorHandler(uniformErrorHandler),
	)
}

// GetHealthz handles GET /healthz.
func (h *Handler) GetHealthz(_ context.Context) (*openapi.StatusResponse, error) {
	return &openapi.StatusResponse{Status: "ok"}, nil
}

// GetReadyz handles GET /readyz.
func (h *Handler) GetReadyz(ctx context.Context) (openapi.GetReadyzRes, error) {
	if h.readyCheck != nil {
		if err := h.readyCheck(ctx); err != nil {
			r := errResponse("not_ready", "service not ready")
			return &r, nil
		}
	}
	return &openapi.StatusResponse{Status: "ok"}, nil
}
