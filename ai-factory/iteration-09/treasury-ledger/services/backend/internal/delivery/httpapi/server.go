package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// Server owns the HTTP listener, server lifecycle, and assembled routes.
type Server struct {
	handler http.Handler
	addr    string
}

// NewServer assembles the REST API routes from the wired CQRS buses and delivery config.
func NewServer(commands *command.Bus, queries *query.Bus, cfg Config, outer ...func(http.Handler) http.Handler) (*Server, error) {
	if commands == nil || queries == nil {
		return nil, fmt.Errorf("command and query buses are required")
	}
	auth, err := NewAuthenticator(cfg.APIUsers)
	if err != nil {
		return nil, err
	}
	verifier, err := NewWebhookVerifier([]byte(cfg.PaymentProviderWebhookSecret), cfg.WebhookTolerance, time.Now)
	if err != nil {
		return nil, err
	}
	handler, err := NewHTTPHandler(NewHandler(commands, queries, time.Now), auth, verifier, outer...)
	if err != nil {
		return nil, err
	}
	return &Server{handler: handler, addr: cfg.HTTPAddr}, nil
}

// Handler returns the assembled HTTP route handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// Run serves the REST API on the configured address.
func (s *Server) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, listener)
}

// Serve serves the REST API on an existing listener.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	server := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
		return nil
	}
}

// NewHTTPHandler builds the ogen server with webhook and optional outer HTTP middleware.
func NewHTTPHandler(handler *Handler, auth *Authenticator, verifier *WebhookVerifier, outer ...func(http.Handler) http.Handler) (http.Handler, error) {
	if handler == nil || auth == nil || verifier == nil {
		return nil, fmt.Errorf("http handler dependencies are required")
	}
	server, err := ogen.NewServer(handler, auth)
	if err != nil {
		return nil, err
	}
	h := verifier.Middleware(server)
	for i := len(outer) - 1; i >= 0; i-- {
		if outer[i] != nil {
			h = outer[i](h)
		}
	}
	return h, nil
}
