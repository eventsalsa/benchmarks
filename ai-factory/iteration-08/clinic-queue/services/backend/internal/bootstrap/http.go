package bootstrap

import (
	"net/http"
	"time"

	deliveryhttp "clinic-queue/backend/internal/delivery/http"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

func newHTTPHandler(cfg Config, busRuntime *busRuntime) (http.Handler, error) {
	tokens := make(map[string]deliveryhttp.Principal, len(cfg.Tokens))
	for _, token := range cfg.Tokens {
		tokens[token.Token] = deliveryhttp.Principal{Subject: token.Subject, Roles: token.Roles}
	}
	authenticator := deliveryhttp.NewStaticTokenAuthenticator(tokens)
	securityHandler := &deliveryhttp.SecurityHandler{Authenticator: authenticator}
	deliveryHandler := deliveryhttp.NewHandler(busRuntime.commandBus, busRuntime.queryBus, time.Now)
	return ogenapi.NewServer(
		deliveryHandler,
		securityHandler,
		ogenapi.WithErrorHandler(deliveryhttp.ErrorHandler),
	)
}
